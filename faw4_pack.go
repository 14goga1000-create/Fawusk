package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"engine"
)

type faw4Item struct {
	path, name string
	info       os.FileInfo
	mode       uint32
	symlink    bool
	link       string
}

// planFAW4 is the Lstat-based planner: unlike the legacy planner it accepts
// symbolic links (stored as metadata + relative target) and records Unix mode
// bits for every entry.
func planFAW4(ctx context.Context, inputs []string, output string) ([]faw4Item, int64, error) {
	if len(inputs) == 0 {
		return nil, 0, errors.New(faw4Tr("Укажите хотя бы один файл или папку"))
	}
	out, _ := filepath.Abs(output)
	seen := map[string]bool{}
	roots := map[string]bool{}
	var entries []faw4Item
	var total int64
	for _, p := range inputs {
		abs, e := filepath.Abs(p)
		if e != nil {
			return nil, 0, e
		}
		key := strings.ToLower(abs)
		if roots[key] {
			continue
		}
		roots[key] = true
		root := filepath.Base(abs)
		if root == "." || root == string(filepath.Separator) {
			return nil, 0, errors.New(faw4Tr("Выберите папку, а не корень диска"))
		}
		e = filepath.Walk(abs, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if e := check(ctx); e != nil {
				return e
			}
			if strings.EqualFold(p, out) {
				return errors.New(faw4Tr("Архив нельзя сохранить внутрь папки, которую упаковываете"))
			}
			isSymlink := info.Mode()&os.ModeSymlink != 0
			var link string
			if isSymlink {
				target, e := os.Readlink(p)
				if e != nil {
					return e
				}
				target, e = normalizeFAW4LinkTarget(target)
				if e != nil {
					return e
				}
				link = target
			} else {
				if isLink(info) || platformUnsafe(p, info) {
					return fmt.Errorf(faw4Tr("Симлинки, junction и специальные файлы не поддерживаются: %s"), p)
				}
				if !info.IsDir() && !info.Mode().IsRegular() {
					return fmt.Errorf(faw4Tr("Неподдерживаемый тип файла: %s"), p)
				}
			}
			rel, e := filepath.Rel(abs, p)
			if e != nil {
				return e
			}
			name := root
			if rel != "." {
				name += "/" + filepath.ToSlash(rel)
			}
			clean, e := safeName(name)
			if e != nil {
				return e
			}
			if isSymlink {
				if e := validateFAW4SymlinkTarget(clean, link); e != nil {
					return fmt.Errorf("%s: %w", p, e)
				}
			}
			key := strings.ToLower(clean)
			if seen[key] {
				return fmt.Errorf(faw4Tr("Повторяется путь в архиве: %s"), name)
			}
			seen[key] = true
			if len(entries) >= maxFiles {
				return errors.New(faw4Tr("Лимит alpha: 100 000 объектов"))
			}
			if !info.IsDir() && !isSymlink {
				if uint64(info.Size()) > maxSingle {
					return errors.New(faw4Tr("Лимит alpha: 8 ГиБ на один файл"))
				}
				total += info.Size()
				if total < 0 || uint64(total) > maxTotal {
					return errors.New(faw4Tr("Лимит alpha: 20 ГиБ суммарно"))
				}
			}
			entryName := clean
			if info.IsDir() {
				entryName += "/"
			}
			entries = append(entries, faw4Item{path: p, name: entryName, info: info, mode: faw4UnixMode(info.Mode()), symlink: isSymlink, link: link})
			return nil
		})
		if e != nil {
			return nil, 0, e
		}
		if st, e := os.Stat(abs); e == nil && st.IsDir() {
			rel, e := filepath.Rel(abs, out)
			if e == nil && (rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")) {
				return nil, 0, errors.New(faw4Tr("Сохраните архив вне упаковываемой папки"))
			}
		}
	}
	return entries, total, nil
}

type faw4BlockJob struct {
	index uint32
	raw   []byte
	size  int
	done  chan faw4BlockResult
}

type faw4BlockResult struct {
	index   uint32
	raw     []byte
	stored  []byte
	rawSize int
	codec   byte
	hash    [32]byte
	err     error
}

func faw4CompressBlock(mode string, raw []byte, zenc *engine.ZstdEncoder, xzbuf *bytes.Buffer) (byte, []byte, error) {
	bestCodec := byte(faw4CodecRaw)
	var best []byte
	bestLen := len(raw)
	if mode == "zstd" || mode == "auto" {
		if zenc == nil {
			return 0, nil, errors.New("Zstandard encoder unavailable")
		}
		enc := zenc.EncodeAll(raw, nil)
		if len(enc) > 0 && len(enc) < bestLen {
			bestCodec = faw4CodecZstd
			best = enc
			bestLen = len(enc)
		}
	}
	if mode == "lzma2" || mode == "auto" {
		xzbuf.Reset()
		zw, e := engine.NewXZWriter(xzbuf)
		if e != nil {
			return 0, nil, e
		}
		if _, e = zw.Write(raw); e != nil {
			zw.Close()
			return 0, nil, e
		}
		if e = zw.Close(); e != nil {
			return 0, nil, e
		}
		if xzbuf.Len() > 0 && xzbuf.Len() < bestLen {
			bestCodec = faw4CodecXZ
			best = append([]byte(nil), xzbuf.Bytes()...)
			bestLen = len(best)
		}
	}
	if best == nil {
		best = raw
	}
	return bestCodec, best, nil
}

func faw4Random(b []byte) error {
	_, e := rand.Read(b)
	return e
}

func faw4ChangedError() error {
	return errors.New(faw4Tr("Файл изменился во время упаковки; повторите операцию"))
}

func faw4TempExistingError() error {
	return errors.New(faw4Tr("Файл назначения уже существует или недоступен"))
}

func packFAW4(ctx context.Context, inputs []string, output string, level int, progress report) (err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if progress == nil {
		progress = func(int, string) {}
	}
	opts := faw4OptionsFrom(ctx)
	if opts.RecoveryPercent < 0 || opts.RecoveryPercent > 5 {
		return errors.New("Запись восстановления FAW 4 должна быть от 1 до 5 %")
	}
	if opts.VolumeSize < 0 {
		return errors.New("Недопустимый размер тома FAW 4")
	}
	if level < 1 {
		level = 1
	}
	if level > 9 {
		level = 9
	}
	codec, e := faw4NormalizeCodec(opts.Codec)
	if e != nil {
		return e
	}
	if len(opts.Password) > faw4MaxPasswordLen {
		return errors.New("Слишком длинный пароль архива")
	}
	if codec == "auto" && strings.TrimSpace(opts.Codec) == "" {
		if level <= 4 {
			codec = "zstd"
		} else {
			codec = "auto"
		}
	}
	blockSize := faw4BlockSizeForLevel(level)
	if !strings.EqualFold(filepath.Ext(output), ".faw") {
		return errors.New(faw4Tr("Имя архива должно заканчиваться на .faw"))
	}
	if _, e := os.Lstat(output); e == nil {
		return faw4TempExistingError()
	} else if !os.IsNotExist(e) {
		return e
	}
	if opts.VolumeSize > 0 {
		if matches, _ := filepath.Glob(output + ".[0-9][0-9][0-9]*"); len(matches) > 0 {
			return faw4TempExistingError()
		}
	}
	if e := ensureParents(filepath.Dir(output)); e != nil {
		return e
	}
	progress(0, faw4Tr("Проверка файлов…"))
	items, total, e := planFAW4(ctx, inputs, output)
	if e != nil {
		return e
	}
	if total < 0 {
		return errors.New(faw4Tr("Лимит alpha: 20 ГиБ суммарно"))
	}

	hdr := faw4Header{CodecHint: faw4CodecHint(codec), BlockSize: uint32(blockSize)}
	if opts.Password != "" {
		hdr.Flags |= faw4FlagEncrypted
		hdr.KDFIterations = faw4KDFIterations
		if e := faw4Random(hdr.Salt[:]); e != nil {
			return e
		}
		if e := faw4Random(hdr.BaseNonce[:]); e != nil {
			return e
		}
	}
	if opts.RecoveryPercent > 0 {
		hdr.Flags |= faw4FlagRecovery
	}
	headerBytes := hdr.build()
	var aead *faw4Cipher
	if opts.Password != "" {
		aead, e = newFAW4Cipher(opts.Password, hdr.Salt[:], int(hdr.KDFIterations), hdr.BaseNonce)
		if e != nil {
			return e
		}
	}

	tmp, e := os.CreateTemp(filepath.Dir(output), ".fawusk-*.tmp")
	if e != nil {
		return e
	}
	tmpName := tmp.Name()
	closed := false
	defer func() {
		if !closed {
			tmp.Close()
		}
		os.Remove(tmpName)
	}()
	if _, e = tmp.Write(headerBytes); e != nil {
		return e
	}
	offset := int64(faw4HeaderSize)

	// Bounded parallel block compression pipeline.
	nBlocks := int((uint64(total) + uint64(blockSize) - 1) / uint64(blockSize))
	workers := resourceWorkers(runtime.GOMAXPROCS(0), max(1, nBlocks), currentSettings())
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan *faw4BlockJob, workers)
	var wg sync.WaitGroup
	var stopOnce sync.Once
	stopWorkers := func() {
		stopOnce.Do(func() {
			close(jobs)
			wg.Wait()
		})
	}
	defer stopWorkers()
	window := uint64(zstdWindowFor(uint64(total), uint64(blockSize)))
	if window < 64<<10 {
		window = 64 << 10
	}
	needZstd := codec == "zstd" || codec == "auto"
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var zenc *engine.ZstdEncoder
			var zerr error
			if needZstd {
				zenc, zerr = engine.NewZstdWriter(nil, engine.ZstdEncodeOptions{Level: faw4LevelQuality(level), WindowSize: window, Concurrency: 1, LowerEncoderMem: true})
				if zenc != nil {
					defer zenc.Close()
				}
			}
			var xzbuf bytes.Buffer
			for job := range jobs {
				res := faw4BlockResult{index: job.index, raw: job.raw, rawSize: job.size}
				if zerr != nil {
					res.err = zerr
					job.done <- res
					continue
				}
				res.hash = sha256.Sum256(job.raw[:job.size])
				res.codec, res.stored, res.err = faw4CompressBlock(codec, job.raw[:job.size], zenc, &xzbuf)
				if res.err == nil && aead != nil {
					res.stored, res.err = aead.sealFrame(headerBytes, faw4FrameData, job.index, res.stored)
				}
				job.done <- res
			}
		}()
	}

	rawPool := make(chan []byte, workers+2)
	getRawBuf := func() []byte {
		select {
		case b := <-rawPool:
			return b[:0]
		default:
			return make([]byte, 0, blockSize+16)
		}
	}
	var pending []chan faw4BlockResult
	consumeOne := func(blocks *[]faw4Block) error {
		if len(pending) == 0 {
			return nil
		}
		ch := pending[0]
		r := <-ch
		pending = pending[1:]
		if r.raw != nil {
			defer func() {
				if cap(r.raw) >= blockSize+16 {
					select {
					case rawPool <- r.raw[:0]:
					default:
					}
				}
			}()
		}
		if r.err != nil {
			return r.err
		}
		if e := check(ctx); e != nil {
			return e
		}
		if _, e := tmp.Write(r.stored); e != nil {
			return e
		}
		if uint64(len(r.stored)) > maxTotal+(1<<30) || offset > int64(maxTotal)+(1<<30)-int64(len(r.stored)) {
			return errors.New("Слишком большой архив FAW 4")
		}
		*blocks = append(*blocks, faw4Block{Stored: uint64(len(r.stored)), Raw: uint64(r.rawSize), Codec: r.codec, Hash: r.hash})
		offset += int64(len(r.stored))
		return nil
	}

	var blocks []faw4Block
	var entries []faw4Entry
	raw := getRawBuf()
	blockIndex := uint32(0)
	var cursor uint64
	flush := func() error {
		if len(raw) == 0 {
			return nil
		}
		if e := check(ctx); e != nil {
			return e
		}
		for len(pending) >= workers {
			if e := consumeOne(&blocks); e != nil {
				return e
			}
		}
		idx := blockIndex
		blockIndex++
		job := &faw4BlockJob{index: idx, raw: raw, size: len(raw), done: make(chan faw4BlockResult, 1)}
		pending = append(pending, job.done)
		jobs <- job
		raw = getRawBuf()
		return nil
	}

	counter := &copying{ctx: ctx, total: total, report: progress}
	emitWorkProgress(ctx, "pack", 0, total)
	for _, it := range items {
		if e := check(ctx); e != nil {
			return e
		}
		name := strings.TrimSuffix(it.name, "/")
		stamp := it.info.ModTime().Unix()
		if it.symlink {
			entries = append(entries, faw4Entry{archiveEntry: archiveEntry{Name: name, Directory: false, SizeKnown: false, Modified: stamp, DateKnown: true, Mode: it.mode, Symlink: true, Link: it.link}})
			continue
		}
		if it.info.IsDir() {
			entries = append(entries, faw4Entry{archiveEntry: archiveEntry{Name: name, Directory: true, SizeKnown: false, Modified: stamp, DateKnown: true, Mode: it.mode}})
			continue
		}
		ent := faw4Entry{archiveEntry: archiveEntry{Name: name, Size: uint64(it.info.Size()), SizeKnown: true, Modified: stamp, DateKnown: true, Mode: it.mode}}
		src, e := os.Open(it.path)
		if e != nil {
			return e
		}
		st, e := src.Stat()
		if e != nil || !st.Mode().IsRegular() || st.Size() != it.info.Size() || !st.ModTime().Equal(it.info.ModTime()) || !os.SameFile(st, it.info) {
			src.Close()
			return faw4ChangedError()
		}
		hash := sha256.New()
		counter.label = faw4Tr("Упаковка: ") + name
		left := it.info.Size()
		readErr := func() error {
			for left > 0 {
				if e := check(ctx); e != nil {
					return e
				}
				n := int64(blockSize - len(raw))
				if n > left {
					n = left
				}
				old := len(raw)
				raw = raw[:old+int(n)]
				if _, e := io.ReadFull(src, raw[old:]); e != nil {
					return e
				}
				hash.Write(raw[old:])
				if _, e := counter.Write(raw[old:]); e != nil {
					return e
				}
				left -= n
				cursor += uint64(n)
				if len(raw) == blockSize {
					if e := flush(); e != nil {
						return e
					}
				}
			}
			var extra [1]byte
			if n, er := src.Read(extra[:]); n != 0 || (er != nil && er != io.EOF) {
				return faw4ChangedError()
			}
			after, e := src.Stat()
			if e != nil || after.Size() != st.Size() || !after.ModTime().Equal(st.ModTime()) {
				return faw4ChangedError()
			}
			return nil
		}()
		src.Close()
		if readErr != nil {
			return readErr
		}
		copy(ent.Hash[:], hash.Sum(nil))
		entries = append(entries, ent)
	}
	if e := flush(); e != nil {
		return e
	}
	for len(pending) > 0 {
		if e := consumeOne(&blocks); e != nil {
			return e
		}
	}
	stopWorkers()
	if cursor != uint64(total) {
		return errors.New("Размеры каталога FAW 4 не совпадают")
	}

	// Catalogue: zstd-compressed (if smaller), encrypted when password is set.
	cat := faw4Catalogue{Total: uint64(total), Blocks: blocks, Entries: entries}
	rawCat, e := encodeFAW4Catalogue(&cat)
	if e != nil {
		return e
	}
	catCodec := uint32(0)
	catPayload := rawCat
	if len(rawCat) > 0 {
		catWindow := uint64(zstdWindowFor(uint64(len(rawCat)), 8<<20))
		if catWindow < 64<<10 {
			catWindow = 64 << 10
		}
		zc, zerr := engine.NewZstdWriter(nil, engine.ZstdEncodeOptions{Level: engine.ZstdDefault, WindowSize: catWindow, Concurrency: 1, LowerEncoderMem: true})
		if zerr != nil {
			return zerr
		}
		zipped := zc.EncodeAll(rawCat, nil)
		zc.Close()
		if len(zipped) > 0 && len(zipped) < len(rawCat) {
			catCodec = 1
			catPayload = zipped
		}
	}
	catStored := catPayload
	if aead != nil {
		catStored, e = aead.sealFrame(headerBytes, faw4FrameCatalogue, faw4CatalogueCounter, catPayload)
		if e != nil {
			return e
		}
	}
	catOffset := uint64(offset)
	if _, e := tmp.Write(catStored); e != nil {
		return e
	}
	offset += int64(len(catStored))

	var recoveryOffset, recoveryStored uint64
	if opts.RecoveryPercent > 0 {
		recoveryOffset = uint64(offset)
		rs, e := faw4WriteRecovery(ctx, tmp, offset, opts.RecoveryPercent, workers)
		if e != nil {
			return e
		}
		recoveryStored = uint64(rs)
		offset += rs
	}

	trailer := faw4Trailer{CatalogueOffset: catOffset, CatalogueStored: uint64(len(catStored)), RecoveryOffset: recoveryOffset, RecoveryStored: recoveryStored, CatalogueCodec: catCodec}
	trailerBytes := trailer.build(headerBytes, catStored)
	if len(rawCat) > 0 {
		clear(rawCat)
	}
	if len(catPayload) > 0 {
		clear(catPayload)
	}
	if len(catStored) > 0 {
		clear(catStored)
	}
	if _, e := tmp.WriteAt(trailerBytes, offset); e != nil {
		return e
	}
	offset += faw4TrailerSize
	if st, e := tmp.Stat(); e != nil {
		return e
	} else if st.Size() != offset {
		if e := tmp.Truncate(offset); e != nil {
			return e
		}
	}
	if e := check(ctx); e != nil {
		return e
	}
	if e := tmp.Sync(); e != nil {
		return e
	}
	if e := tmp.Close(); e != nil {
		closed = true
		return e
	}
	closed = true

	emitWorkProgress(ctx, "save", 0, 0)
	if e := beforeArchivePublish(ctx, tmpName); e != nil {
		return e
	}
	emitWorkProgress(ctx, "save", 0, 0)
	if opts.VolumeSize > 0 {
		if e := faw4PublishVolumes(ctx, tmpName, output, opts.VolumeSize, offset, progress); e != nil {
			return e
		}
	} else {
		if e := publishFile(tmpName, output); e != nil {
			return e
		}
	}
	progress(100, faw4Tr("Готово: ")+output)
	return nil
}

func faw4PublishVolumes(ctx context.Context, tempName, output string, volumeSize, total int64, progress report) error {
	if volumeSize <= 0 {
		return errors.New("Недопустимый размер тома FAW 4")
	}
	nVol := int((total + volumeSize - 1) / volumeSize)
	if nVol < 1 {
		nVol = 1
	}
	if nVol > faw4MaxVolumes {
		return errors.New("Слишком много томов FAW 4")
	}
	if _, e := os.Lstat(output); e == nil {
		return faw4TempExistingError()
	} else if !os.IsNotExist(e) {
		return e
	}
	targets := make([]string, nVol)
	for i := range targets {
		targets[i] = fmt.Sprintf("%s.%03d", output, i+1)
		if _, e := os.Lstat(targets[i]); e == nil {
			return faw4TempExistingError()
		} else if !os.IsNotExist(e) {
			return e
		}
	}
	src, e := os.Open(tempName)
	if e != nil {
		return e
	}
	defer src.Close()
	dir := filepath.Dir(output)
	type volFile struct {
		tmp, final string
	}
	vols := make([]volFile, nVol)
	var written int64
	defer func() {
		for _, v := range vols {
			if v.tmp != "" {
				os.Remove(v.tmp)
			}
		}
	}()
	buf := make([]byte, 256*1024)
	for i := 0; i < nVol; i++ {
		if e := check(ctx); e != nil {
			return e
		}
		expected := volumeSize
		if rem := total - written; rem < expected {
			expected = rem
		}
		vf, e := os.CreateTemp(dir, ".fawusk-vol-*.tmp")
		if e != nil {
			return e
		}
		vols[i].tmp = vf.Name()
		vols[i].final = targets[i]
		n, ce := io.CopyBuffer(vf, io.LimitReader(src, expected), buf)
		if ce == nil && n != expected {
			ce = io.ErrUnexpectedEOF
		}
		if ce == nil {
			ce = vf.Sync()
		}
		if cl := vf.Close(); ce == nil {
			ce = cl
		}
		if ce != nil {
			return ce
		}
		written += n
		emitWorkProgress(ctx, "save", written, total)
		if progress != nil {
			progress(int(written*99/max(int64(1), total)), faw4Tr("Сохранение томов…"))
		}
	}
	if written != total {
		return io.ErrUnexpectedEOF
	}
	published := make([]string, 0, nVol)
	for i := range vols {
		if e := check(ctx); e != nil {
			for _, p := range published {
				os.Remove(p)
			}
			return e
		}
		if e := publishFile(vols[i].tmp, vols[i].final); e != nil {
			for _, p := range published {
				os.Remove(p)
			}
			return e
		}
		vols[i].tmp = ""
		published = append(published, vols[i].final)
	}
	return nil
}
