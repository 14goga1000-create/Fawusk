package faw5

import (
	"bytes"
	"engine/v2/internal/checksum"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"engine/v2/internal/faweng"
	"engine/v2/internal/zstd"
)

type packItem struct {
	disk string
	rec  manifestRec
}

func statToRec(path, name string, info fs.FileInfo, isDir bool) manifestRec {
	mode := info.Mode().Perm()
	mt := info.ModTime()
	size := uint64(info.Size())
	if isDir {
		size = 0 // directory sizes are filesystem-dependent (e.g. 4096 on Linux)
	}
	return manifestRec{
		name:      name,
		isDir:     isDir,
		mode:      mode,
		mtimeSec:  mt.Unix(),
		mtimeNsec: uint32(mt.Nanosecond()),
		size:      size,
	}
}

func collectPacked(roots []string, maxEntries int) ([]packItem, error) {
	items := make([]packItem, 0, 16)
	seen := make(map[string]struct{})
	add := func(disk string, rec manifestRec) error {
		if maxEntries > 0 && len(items) >= maxEntries {
			return ErrLimit
		}
		if err := validName(rec.name); err != nil {
			return errors.New("faw5: invalid entry name")
		}
		if _, ok := seen[rec.name]; ok {
			return errors.New("faw5: duplicate entry name")
		}
		seen[rec.name] = struct{}{}
		items = append(items, packItem{disk: disk, rec: rec})
		return nil
	}
	for _, root := range roots {
		if root == "" {
			return nil, errors.New("faw5: empty root")
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		abs = filepath.Clean(abs)
		base := filepath.Base(abs)
		if base == "." || base == string(filepath.Separator) || base == "/" || base == "\\" {
			return nil, errors.New("faw5: invalid root name")
		}
		baseSlash := filepath.ToSlash(base)
		linfo, err := os.Lstat(abs)
		if err != nil {
			return nil, err
		}
		if linfo.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("faw5: symlink root unsupported")
		}
		if linfo.Mode().IsRegular() {
			if err := add(abs, statToRec(abs, baseSlash, linfo, false)); err != nil {
				return nil, err
			}
			continue
		}
		if !linfo.IsDir() {
			return nil, errors.New("faw5: unsupported root type")
		}
		if err := add(abs, statToRec(abs, baseSlash, linfo, true)); err != nil {
			return nil, err
		}
		err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if p == abs {
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				return errors.New("faw5: symlinks are unsupported")
			}
			rel, rerr := filepath.Rel(abs, p)
			if rerr != nil {
				return rerr
			}
			name := baseSlash + "/" + filepath.ToSlash(rel)
			info, ierr := d.Info()
			if ierr != nil {
				return ierr
			}
			if d.IsDir() {
				return add(p, statToRec(p, name, info, true))
			}
			if !info.Mode().IsRegular() {
				return errors.New("faw5: unsupported entry type")
			}
			return add(p, statToRec(p, name, info, false))
		})
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func fe1Level(l Level) faweng.Level {
	switch l {
	case LevelFast:
		return faweng.LevelFast
	case LevelBest:
		return faweng.LevelBest
	default:
		return faweng.LevelBalanced
	}
}

func zstdLevel(l Level) zstd.EncoderLevel {
	switch l {
	case LevelFast:
		return zstd.SpeedFastest
	case LevelBest:
		return zstd.SpeedBestCompression
	default:
		return zstd.SpeedDefault
	}
}

func encodeChunk(raw []byte, codec Codec, level Level) ([]byte, uint8, error) {
	if codec == CodecStore {
		return raw, chunkStore, nil
	}
	if codec == CodecZstd {
		var b bytes.Buffer
		w, err := zstd.NewWriter(&b, zstd.EncodeOptions{Level: zstdLevel(level)})
		if err != nil {
			return nil, 0, err
		}
		if _, err := w.Write(raw); err != nil {
			return nil, 0, err
		}
		if err := w.Close(); err != nil {
			return nil, 0, err
		}
		if b.Len() < len(raw) {
			return b.Bytes(), chunkZstd, nil
		}
		return raw, chunkStore, nil
	}
	comp := faweng.EncodeBlock(raw, fe1Level(level))
	if len(comp) > 0 && len(comp) < len(raw) {
		return comp, chunkFE1, nil
	}
	return raw, chunkStore, nil
}

func writeAll(dst io.Writer, p []byte) error {
	for len(p) > 0 {
		n, err := dst.Write(p)
		if n > 0 {
			p = p[n:]
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
	}
	return nil
}

// Pack creates a FAW 5 archive from roots and writes it to dst.
func Pack(dst io.Writer, roots []string, opts Options) (Stats, error) {
	var st Stats
	if dst == nil {
		return st, errors.New("faw5: nil writer")
	}
	if err := opts.normalize(); err != nil {
		return st, err
	}
	items, err := collectPacked(roots, opts.MaxEntries)
	if err != nil {
		return st, err
	}
	if len(items) > maxCount {
		return st, errors.New("faw5: too many entries")
	}
	cctx, err := newCryptoContext(opts.Password)
	if err != nil {
		return st, err
	}
	spool, err := os.CreateTemp("", "faw5-pack-*")
	if err != nil {
		return st, err
	}
	spoolName := spool.Name()
	defer func() {
		spool.Close()
		os.Remove(spoolName)
	}()

	cutter := newChunkCutter(opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax)
	chunkBuf := make([]byte, cutter.max)
	chunks := make([]chunkMeta, 0, 16)
	dedup := make(map[[32]byte]uint32)
	refs := make([]uint32, 0, 32)
	recs := make([]manifestRec, 0, len(items))
	var payloadBytes uint64
	var fileBytes uint64
	var uniqueBytes uint64
	var files, dirs int

	for i := range items {
		rec := items[i].rec
		if rec.isDir {
			dirs++
			recs = append(recs, rec)
			continue
		}
		files++
		rec.firstChunk = uint32(len(refs))
		f, err := os.Open(items[i].disk)
		if err != nil {
			return st, err
		}
		var fileRaw uint64
		err = forEachChunkBuf(f, cutter, chunkBuf, func(chunk []byte) error {
			fileRaw += uint64(len(chunk))
			h := cctx.hashChunk(chunk)
			if idx, ok := dedup[h]; ok {
				refs = append(refs, idx)
				return nil
			}
			if len(chunks) >= maxCount || len(chunks) >= int(metadataNonceIndex) {
				return errors.New("faw5: too many chunks")
			}
			idx := uint32(len(chunks))
			encoded, ccodec, eerr := encodeChunk(chunk, opts.Codec, opts.Level)
			if eerr != nil {
				return eerr
			}
			if cctx.encrypted {
				sealed, serr := cctx.sealChunk(idx, encoded)
				if serr != nil {
					return serr
				}
				encoded = sealed
			}
			if len(encoded) == 0 || len(encoded) > maxChunkMax+2048 {
				return errors.New("faw5: encoded chunk out of range")
			}
			cm := chunkMeta{
				hash:      h,
				offset:    payloadBytes,
				storedLen: uint32(len(encoded)),
				rawLen:    uint32(len(chunk)),
				codec:     ccodec,
			}
			if err := writeAll(spool, encoded); err != nil {
				return err
			}
			dedup[h] = idx
			chunks = append(chunks, cm)
			payloadBytes += uint64(len(encoded))
			uniqueBytes += uint64(len(chunk))
			refs = append(refs, idx)
			return nil
		})
		cerr := f.Close()
		if err != nil {
			return st, err
		}
		if cerr != nil {
			return st, cerr
		}
		if fileRaw != rec.size {
			return st, errors.New("faw5: file changed during pack")
		}
		rec.chunkCount = uint32(len(refs)) - rec.firstChunk
		fileBytes += rec.size
		recs = append(recs, rec)
	}
	if payloadBytes > uint64(^uint64(0)) {
		return st, ErrCorrupt
	}
	st = Stats{
		Files:        files,
		Dirs:         dirs,
		RawBytes:     fileBytes,
		UniqueBytes:  uniqueBytes,
		UniqueChunks: len(chunks),
		StoredBytes:  payloadBytes,
	}
	if fileBytes >= uniqueBytes {
		st.DedupSaved = fileBytes - uniqueBytes
	}

	payloadStart := uint64(HeaderSize)
	var flags uint8
	if cctx.encrypted {
		flags |= flagEncrypted | flagKeyedDedup
		payloadStart += CryptoHeaderSize
	}
	useRecovery := opts.RecoveryPercent > 0 && len(chunks) > 0
	if useRecovery {
		flags |= flagRecovery
	}
	h := header{
		flags:       flags,
		codec:       opts.Codec,
		level:       opts.Level,
		chunkMin:    uint32(opts.ChunkMin),
		chunkAvg:    uint32(opts.ChunkAvg),
		chunkMax:    uint32(opts.ChunkMax),
		fileCount:   uint32(len(recs)),
		chunkCount:  uint32(len(chunks)),
		rawBytes:    fileBytes,
		uniqueBytes: uniqueBytes,
		storedBytes: payloadBytes,
		indexOffset: payloadStart + payloadBytes,
	}
	meta := make([]byte, 0, 256)
	meta = append(meta, encodeManifest(recs)...)
	meta = append(meta, encodeRefs(refs)...)
	meta = append(meta, encodeChunks(chunks)...)
	var outMeta []byte
	if cctx.encrypted {
		outMeta, err = cctx.sealMetadata(meta)
		if err != nil {
			return st, err
		}
	} else {
		outMeta = meta
	}
	hdrBytes := make([]byte, HeaderSize)
	putHeader(hdrBytes, h)
	var cryptoBytes []byte
	if cctx.encrypted {
		cryptoBytes = make([]byte, CryptoHeaderSize)
		putCryptoHeader(cryptoBytes, cctx)
	}
	hasher := checksum.NewSHA256()
	hasher.Write(hdrBytes)
	if cctx.encrypted {
		hasher.Write(cryptoBytes)
	}
	hasher.Write(outMeta)
	var trailer [TrailerSize]byte
	copy(trailer[:], hasher.Sum(nil))

	if err := writeAll(dst, hdrBytes); err != nil {
		return st, err
	}
	if cctx.encrypted {
		if err := writeAll(dst, cryptoBytes); err != nil {
			return st, err
		}
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return st, err
	}
	copied, err := io.Copy(dst, io.LimitReader(spool, int64(payloadBytes)))
	if err != nil {
		return st, err
	}
	if uint64(copied) != payloadBytes {
		return st, io.ErrShortWrite
	}
	if err := writeAll(dst, outMeta); err != nil {
		return st, err
	}
	if err := writeAll(dst, trailer[:]); err != nil {
		return st, err
	}
	if useRecovery {
		mainSize := h.indexOffset + uint64(len(outMeta)) + TrailerSize
		if err := appendRecovery(dst, opts.RecoveryPercent, mainSize, hdrBytes, cryptoBytes, outMeta, chunks, spool); err != nil {
			return st, err
		}
	}
	return st, nil
}
