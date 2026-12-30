package faw5

import (
	"engine/v2/internal/checksum"
	"engine/v2/internal/errfmt"
	"io"
	"os"
	"sort"
)

func (b *updBuilder) finish(dst io.Writer, opts Options) (UpdateStats, error) {
	var stats UpdateStats
	names := make([]string, 0, len(b.entries))
	for name := range b.entries {
		if validName(name) != nil {
			return stats, errfmt.Errorf("faw5: invalid name %q", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > maxCount {
		return stats, errfmt.Errorf("faw5: too many entries")
	}
	recs := make([]manifestRec, 0, len(names))
	finalRefs := make([]uint32, 0, len(b.a.refs))
	finalIDs := make([]int, 0, len(b.inters))
	seen := make(map[int]int, len(b.inters))
	var rawBytes uint64
	for _, name := range names {
		e := b.entries[name]
		rec := e.rec
		rec.name = name
		if rec.mode&^0o777 != 0 {
			rec.mode &= 0o777
		}
		if rec.isDir {
			rec.firstChunk, rec.chunkCount, rec.size = 0, 0, 0
			stats.Dirs++
		} else {
			if len(finalRefs)+len(e.refs) > maxRefs {
				return stats, errfmt.Errorf("faw5: too many chunk references")
			}
			rec.firstChunk = uint32(len(finalRefs))
			rec.chunkCount = uint32(len(e.refs))
			var fsz uint64
			for _, interID := range e.refs {
				if interID < 0 || interID >= len(b.inters) {
					return stats, ErrCorrupt
				}
				fi, ok := seen[interID]
				if !ok {
					fi = len(finalIDs)
					seen[interID] = fi
					finalIDs = append(finalIDs, interID)
				}
				finalRefs = append(finalRefs, uint32(fi))
				fsz += uint64(b.inters[interID].meta.rawLen)
			}
			if fsz != rec.size {
				return stats, errfmt.Errorf("faw5: entry size mismatch for %s", name)
			}
			rawBytes += rec.size
			stats.Files++
		}
		recs = append(recs, rec)
	}
	if len(finalIDs) > maxCount {
		return stats, errfmt.Errorf("faw5: too many chunks")
	}
	payloadStart := int64(HeaderSize)
	if b.out.encrypted {
		payloadStart += CryptoHeaderSize
	}
	chunks := make([]chunkMeta, len(finalIDs))
	var storedBytes, uniqueBytes uint64
	maxChunk := opts.ChunkMax
	for fi, interID := range finalIDs {
		in := b.inters[interID]
		cm := in.meta
		cm.offset = storedBytes
		if int(cm.rawLen) > maxChunk {
			maxChunk = int(cm.rawLen)
		}
		if cm.rawLen == 0 || cm.rawLen > maxChunkMax || cm.storedLen == 0 || cm.codec > chunkZstd {
			return stats, ErrCorrupt
		}
		if b.out.encrypted && cm.storedLen < 16 {
			return stats, ErrCorrupt
		}
		if uint64(cm.storedLen) > uint64(cm.rawLen)+uint64(cm.rawLen)/8+1024+16 {
			return stats, ErrCorrupt
		}
		if in.old >= 0 {
			stats.ReusedChunks++
		} else {
			stats.NewChunks++
		}
		storedBytes += uint64(cm.storedLen)
		uniqueBytes += uint64(cm.rawLen)
		chunks[fi] = cm
	}
	if rawBytes < uniqueBytes {
		return stats, ErrCorrupt
	}
	if stats.ReusedChunks > len(b.a.chunks) {
		return stats, ErrCorrupt
	}
	stats.RemovedChunks = len(b.a.chunks) - stats.ReusedChunks
	stats.Stats = Stats{
		Files: stats.Files, Dirs: stats.Dirs, RawBytes: rawBytes, UniqueBytes: uniqueBytes,
		UniqueChunks: len(chunks), StoredBytes: storedBytes, DedupSaved: rawBytes - uniqueBytes,
	}
	h := b.a.h
	useRecovery := opts.RecoveryPercent > 0 && len(chunks) > 0
	h.flags = b.a.h.flags
	if useRecovery {
		h.flags |= flagRecovery
	} else {
		h.flags &^= flagRecovery
	}
	h.codec = opts.Codec
	h.level = opts.Level
	h.chunkMin = uint32(opts.ChunkMin)
	h.chunkAvg = uint32(opts.ChunkAvg)
	h.chunkMax = uint32(maxChunk)
	h.fileCount = uint32(len(recs))
	h.chunkCount = uint32(len(chunks))
	h.rawBytes = rawBytes
	h.uniqueBytes = uniqueBytes
	h.storedBytes = storedBytes
	h.indexOffset = uint64(payloadStart) + storedBytes
	if len(chunks) >= int(metadataNonceIndex) && b.out.encrypted {
		return stats, errfmt.Errorf("faw5: too many chunks")
	}
	hdr := make([]byte, HeaderSize)
	putHeader(hdr, h)
	meta := make([]byte, 0, len(recs)*40+len(finalRefs)*4+len(chunks)*ChunkEntrySize)
	meta = append(meta, encodeManifest(recs)...)
	meta = append(meta, encodeRefs(finalRefs)...)
	meta = append(meta, encodeChunks(chunks)...)
	var cryptoBytes []byte
	if b.out.encrypted {
		cryptoBytes = make([]byte, CryptoHeaderSize)
		putCryptoHeader(cryptoBytes, b.out)
	}
	outMeta := meta
	if b.out.encrypted {
		var err error
		outMeta, err = b.out.sealMetadata(meta)
		if err != nil {
			return stats, err
		}
	}
	hasher := checksum.NewSHA256()
	hasher.Write(hdr)
	hasher.Write(cryptoBytes)
	hasher.Write(outMeta)
	var trailer [TrailerSize]byte
	copy(trailer[:], hasher.Sum(nil))
	var payloadTmp *os.File
	payloadDst := dst
	if useRecovery {
		var terr error
		payloadTmp, terr = os.CreateTemp("", "faw5-update-payload-*")
		if terr != nil {
			return stats, terr
		}
		payloadName := payloadTmp.Name()
		defer func() {
			payloadTmp.Close()
			os.Remove(payloadName)
		}()
		payloadDst = io.MultiWriter(dst, payloadTmp)
	}
	if err := writeAll(dst, hdr); err != nil {
		return stats, err
	}
	if err := writeAll(dst, cryptoBytes); err != nil {
		return stats, err
	}
	if err := b.writePayloads(payloadDst, finalIDs, chunks); err != nil {
		return stats, err
	}
	if err := writeAll(dst, outMeta); err != nil {
		return stats, err
	}
	if err := writeAll(dst, trailer[:]); err != nil {
		return stats, err
	}
	if useRecovery {
		mainSize := h.indexOffset + uint64(len(outMeta)) + TrailerSize
		if err := appendRecovery(dst, opts.RecoveryPercent, mainSize, hdr, cryptoBytes, outMeta, chunks, payloadTmp); err != nil {
			return stats, err
		}
	}
	return stats, nil
}
