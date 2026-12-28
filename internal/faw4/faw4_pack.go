package faw4

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"engine/v2"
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
		type planNode struct {
			path string
			info os.FileInfo
			link string
			err  error
		}
		var nodes []planNode
		walkErr := filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e := check(ctx); e != nil {
				return e
			}
			if strings.EqualFold(p, out) {
				return errors.New(faw4Tr("Архив нельзя сохранить внутрь папки, которую упаковываете"))
			}
			if len(nodes) >= maxFiles {
				return errors.New(faw4Tr("Лимит alpha: 100 000 объектов"))
			}
			nodes = append(nodes, planNode{path: p})
			return nil
		})
		if walkErr != nil {
			return nil, 0, walkErr
		}
		// Parallel metadata collection (Lstat + symlink target) in walk order.
		metaWorkers := min(len(nodes), effectiveCPU(currentSettings(), runtime.GOMAXPROCS(0)))
		if metaWorkers > 8 {
			metaWorkers = 8
		}
		if metaWorkers > 1 {
			metaJobs := make(chan int, metaWorkers*2)
			var metaWg sync.WaitGroup
			for w := 0; w < metaWorkers; w++ {
				metaWg.Add(1)
				go func() {
					defer metaWg.Done()
					for i := range metaJobs {
						p := nodes[i].path
						st, e := os.Lstat(p)
						if e != nil {
							nodes[i].err = e
							continue
						}
						nodes[i].info = st
						if st.Mode()&os.ModeSymlink != 0 {
							target, e := os.Readlink(p)
							if e == nil {
								target, e = normalizeFAW4LinkTarget(target)
							}
							nodes[i].link = target
							nodes[i].err = e
						}
					}
				}()
			}
			for i := range nodes {
				metaJobs <- i
			}
			close(metaJobs)
			metaWg.Wait()
		} else {
			for i := range nodes {
				p := nodes[i].path
				st, e := os.Lstat(p)
				if e != nil {
					nodes[i].err = e
					continue
				}
				nodes[i].info = st
				if st.Mode()&os.ModeSymlink != 0 {
					target, e := os.Readlink(p)
					if e == nil {
						target, e = normalizeFAW4LinkTarget(target)
					}
					nodes[i].link = target
					nodes[i].err = e
				}
			}
		}
		for ni := range nodes {
			p := nodes[ni].path
			if e := check(ctx); e != nil {
				return nil, 0, e
			}
			if nodes[ni].err != nil {
				return nil, 0, nodes[ni].err
			}
			info := nodes[ni].info
			link := nodes[ni].link
			isSymlink := info.Mode()&os.ModeSymlink != 0
			if !isSymlink {
				if isLink(info) || platformUnsafe(p, info) {
					return nil, 0, fmt.Errorf(faw4Tr("Симлинки, junction и специальные файлы не поддерживаются: %s"), p)
				}
				if !info.IsDir() && !info.Mode().IsRegular() {
					return nil, 0, fmt.Errorf(faw4Tr("Неподдерживаемый тип файла: %s"), p)
				}
			}
			rel, e := filepath.Rel(abs, p)
			if e != nil {
				return nil, 0, e
			}
			name := root
			if rel != "." {
				name += "/" + filepath.ToSlash(rel)
			}
			clean, e := safeName(name)
			if e != nil {
				return nil, 0, e
			}
			if isSymlink {
				if e := validateFAW4SymlinkTarget(clean, link); e != nil {
					return nil, 0, fmt.Errorf("%s: %w", p, e)
				}
			}
			key := strings.ToLower(clean)
			if seen[key] {
				return nil, 0, fmt.Errorf(faw4Tr("Повторяется путь в архиве: %s"), name)
			}
			seen[key] = true
			if len(entries) >= maxFiles {
				return nil, 0, errors.New(faw4Tr("Лимит alpha: 100 000 объектов"))
			}
			if !info.IsDir() && !isSymlink {
				if uint64(info.Size()) > maxSingle {
					return nil, 0, errors.New(faw4Tr("Лимит alpha: 8 ГиБ на один файл"))
				}
				total += info.Size()
				if total < 0 || uint64(total) > maxTotal {
					return nil, 0, errors.New(faw4Tr("Лимит alpha: 20 ГиБ суммарно"))
				}
			}
			entryName := clean
			if info.IsDir() {
				entryName += "/"
			}
			entries = append(entries, faw4Item{path: p, name: entryName, info: info, mode: faw4UnixMode(info.Mode()), symlink: isSymlink, link: link})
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

// faw4PackWorkers chooses the FAW 4 block pipeline parallelism. FAW 4
// workers use LowerEncoderMem encoders and one raw block buffer
// (4-16 MiB) each, so a 96 MiB budget per worker is used instead of the
// more conservative shared group-reader estimate. This lets a 32 MiB
// eight-block archive use one worker per block on multi-core machines.
func faw4PackWorkers(nBlocks int) int {
	s := currentSettings()
	cpu := effectiveCPU(s, runtime.GOMAXPROCS(0))
	if cpu < 1 {
		cpu = 1
	}
	mem := max(1, (s.MemoryMiB-128)/96)
	w := min(nBlocks, cpu, mem)
	if w > 32 {
		w = 32
	}
	if w < 1 {
		w = 1
	}
	return w
}

const faw4ParallelSmallFile = 2 << 20

type faw4ReadJob struct {
	it   faw4Item
	done chan faw4ReadResult
}

type faw4ReadResult struct {
	hash [32]byte
	data []byte
	err  error
}

func faw4ReadSmallFile(ctx context.Context, it faw4Item, bufPool chan []byte) faw4ReadResult {
	var res faw4ReadResult
	if e := check(ctx); e != nil {
		res.err = e
		return res
	}
	size := it.info.Size()
	src, e := os.Open(it.path)
	if e != nil {
		res.err = e
		return res
	}
	st, e := src.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Size() != size || !st.ModTime().Equal(it.info.ModTime()) || !os.SameFile(st, it.info) {
		src.Close()
		if e != nil {
			res.err = e
		} else {
			res.err = faw4ChangedError()
		}
		return res
	}
	var data []byte
	select {
	case b := <-bufPool:
		if cap(b) >= int(size) {
			data = b[:size]
		} else {
			data = make([]byte, size)
		}
	default:
		data = make([]byte, size)
	}
	if size > 0 {
		if _, e := io.ReadFull(src, data); e != nil {
			src.Close()
			res.err = e
			return res
		}
	}
	var extra [1]byte
	if n, er := src.Read(extra[:]); n != 0 || (er != nil && er != io.EOF) {
		src.Close()
		res.err = faw4ChangedError()
		return res
	}
	after, e := src.Stat()
	if e != nil || after.Size() != st.Size() || !after.ModTime().Equal(st.ModTime()) {
		src.Close()
		if e != nil {
			res.err = e
		} else {
			res.err = faw4ChangedError()
		}
		return res
	}
	src.Close()
	if size > 0 {
		res.hash = sha256.Sum256(data)
	} else {
		res.hash = sha256.Sum256(nil)
	}
	res.data = data
	return res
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
	faw4CleanupStaleTemp(filepath.Dir(output))
	progress(0, faw4Tr("Проверка файлов…"))
	hdr := faw4Header{CodecHint: faw4CodecHint(codec), BlockSize: uint32(blockSize)}
	if opts.Password != "" {
		hdr.Flags |= faw4FlagEncrypted
		if e := faw4ApplyPackKDF(opts.KDF, &hdr); e != nil {
			return e
		}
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
	// Start the serial KDF early so scrypt/PBKDF2 overlaps planning, reading,
	// hashing and compression; workers wait for it only at GCM sealing.
	type faw4CipherResult struct {
		c   *faw4Cipher
		err error
	}
	var cipherReady chan faw4CipherResult
	var cipherOnce sync.Once
	var aead *faw4Cipher
	var aeadErr error
	if opts.Password != "" {
		cipherReady = make(chan faw4CipherResult, 1)
		hdrCopy := hdr
		go func() {
			c, ce := newFAW4HeaderCipher(opts.Password, &hdrCopy, hdrCopy.BaseNonce)
			cipherReady <- faw4CipherResult{c: c, err: ce}
		}()
	}
	getCipher := func() (*faw4Cipher, error) {
		if cipherReady == nil {
			return nil, nil
		}
		cipherOnce.Do(func() {
			r := <-cipherReady
			aead, aeadErr = r.c, r.err
		})
		return aead, aeadErr
	}
	defer func() { _, _ = getCipher() }()
	items, total, e := planFAW4(ctx, inputs, output)
	if e != nil {
		return e
	}
	if total < 0 {
		return errors.New(faw4Tr("Лимит alpha: 20 ГиБ суммарно"))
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
	workers := faw4PackWorkers(max(1, nBlocks))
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
				if res.err == nil && opts.Password != "" {
					c, ce := getCipher()
					if ce != nil {
						res.err = ce
					} else if c != nil {
						res.stored, res.err = c.sealFrame(headerBytes, faw4FrameData, job.index, res.stored)
					}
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

	// Parallel read + per-file SHA-256 for small regular files; large files
	// are streamed on the main goroutine. Results are still consumed in
	// catalogue order and block compression stays in order.
	readWorkers := min(workers, 8)
	useParallelRead := readWorkers > 1 && total >= 256<<10
	var smallChans []chan faw4ReadResult
	var readJobs chan faw4ReadJob
	var readWg sync.WaitGroup
	var bufPool chan []byte
	nextJob, inFlight := 0, 0
	windowSize := max(16, readWorkers*2)
	if windowSize > 32 {
		windowSize = 32
	}
	var dispatch func() error
	if useParallelRead {
		smallChans = make([]chan faw4ReadResult, len(items))
		readJobs = make(chan faw4ReadJob, windowSize)
		bufPool = make(chan []byte, windowSize+readWorkers+2)
		for w := 0; w < readWorkers; w++ {
			readWg.Add(1)
			go func() {
				defer readWg.Done()
				for job := range readJobs {
					job.done <- faw4ReadSmallFile(ctx, job.it, bufPool)
				}
			}()
		}
		defer func() {
			close(readJobs)
			readWg.Wait()
			for _, ch := range smallChans {
				if ch != nil {
					select {
					case r := <-ch:
						if r.data != nil {
							clear(r.data)
						}
					default:
					}
				}
			}
		}()
		dispatch = func() error {
			for inFlight < windowSize && nextJob < len(items) {
				it := items[nextJob]
				if it.symlink || it.info.IsDir() || it.info.Size() > faw4ParallelSmallFile {
					nextJob++
					continue
				}
				if e := check(ctx); e != nil {
					return e
				}
				ch := make(chan faw4ReadResult, 1)
				smallChans[nextJob] = ch
				readJobs <- faw4ReadJob{it: it, done: ch}
				inFlight++
				nextJob++
			}
			return nil
		}
		if e := dispatch(); e != nil {
			return e
		}
	}
	returnBuf := func(data []byte) {
		if bufPool != nil && cap(data) > 0 && cap(data) <= faw4ParallelSmallFile {
			select {
			case bufPool <- data[:0]:
			default:
			}
		}
	}

	for i, it := range items {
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
		if useParallelRead && smallChans[i] != nil {
			res := <-smallChans[i]
			smallChans[i] = nil
			inFlight--
			if e := dispatch(); e != nil {
				returnBuf(res.data)
				return e
			}
			if res.err != nil {
				returnBuf(res.data)
				return res.err
			}
			data := res.data
			ent.Hash = res.hash
			counter.label = faw4Tr("Упаковка: ") + name
			if len(data) > 0 {
				if _, e := counter.Write(data); e != nil {
					returnBuf(data)
					return e
				}
				rest := data
				for len(rest) > 0 {
					n := blockSize - len(raw)
					if n > len(rest) {
						n = len(rest)
					}
					old := len(raw)
					raw = raw[:old+n]
					copy(raw[old:], rest[:n])
					rest = rest[n:]
					cursor += uint64(n)
					if len(raw) == blockSize {
						if e := flush(); e != nil {
							returnBuf(data)
							return e
						}
					}
				}
			}
			returnBuf(data)
			entries = append(entries, ent)
			continue
		}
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
	if opts.Password != "" {
		c, ce := getCipher()
		if ce != nil {
			return ce
		}
		if c != nil {
			catStored, e = c.sealFrame(headerBytes, faw4FrameCatalogue, faw4CatalogueCounter, catPayload)
			if e != nil {
				return e
			}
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
	if e := faw4WriteFullAt(tmp, trailerBytes, offset); e != nil {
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
	// Durability: fsync the temporary archive before renaming/publishing it so
	// a crash/power loss after a successful pack cannot leave a zero-length or
	// partially written file under the final name. NoSync opts out (benchmarks
	// / users who prefer speed and accept possible loss of the new archive on
	// power loss; a crash still cannot expose a partial file).
	if !opts.NoSync {
		if e := faw4SyncTempFile(tmp, "archive", tmpName); e != nil {
			return e
		}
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
		if e := faw4PublishVolumes(ctx, tmpName, output, opts.VolumeSize, offset, progress, !opts.NoSync); e != nil {
			return e
		}
	} else {
		if faw4TestArchivePublishHook != nil {
			if e := faw4TestArchivePublishHook(); e != nil {
				return e
			}
		}
		if e := publishFile(tmpName, output); e != nil {
			return e
		}
	}
	progress(100, faw4Tr("Готово: ")+output)
	return nil
}

// Test hooks (nil in production): inject sync/rename failures to verify
// cleanup and rollback paths.
var faw4TestSyncHook func(kind, path string) error
var faw4TestArchivePublishHook func() error

func faw4SyncTempFile(f *os.File, kind, path string) error {
	if faw4TestSyncHook != nil {
		if e := faw4TestSyncHook(kind, path); e != nil {
			return e
		}
	}
	return f.Sync()
}

// faw4TestVolumePublishHook lets tests inject a failure while publishing a
// volume set; nil outside tests.
var faw4TestVolumePublishHook func(index int) error

func faw4PublishVolumes(ctx context.Context, tempName, output string, volumeSize, total int64, progress report, syncFiles bool) error {
	if volumeSize <= 0 {
		return errors.New("Недопустимый размер тома FAW 4")
	}
	nVol := 1
	if total > volumeSize {
		// Compute the count in int64 before converting to int (avoids 32-bit
		// overflow for total > 2 GiB with a tiny volume size).
		nVol64 := (total-1)/volumeSize + 1
		if nVol64 > int64(faw4MaxVolumes) {
			return errors.New("Слишком много томов FAW 4")
		}
		nVol = int(nVol64)
	}
	if nVol < 1 {
		nVol = 1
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
	type syncVol struct {
		f   *os.File
		tmp string
	}
	var pendingSync []syncVol
	var openFiles []*os.File
	vols := make([]volFile, nVol)
	var written int64
	defer func() {
		for _, v := range vols {
			if v.tmp != "" {
				os.Remove(v.tmp)
			}
		}
	}()
	defer func() {
		for _, f := range openFiles {
			_ = f.Close()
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
		openFiles = append(openFiles, vf)
		n, ce := io.CopyBuffer(vf, io.LimitReader(src, expected), buf)
		if ce == nil && n != expected {
			ce = io.ErrUnexpectedEOF
		}
		if syncFiles {
			// Defer fsyncs until all volume data is written: the OS can start
			// writeback of earlier volumes while later ones are written, and
			// every volume is still fsynced before any is published.
			if ce == nil {
				pendingSync = append(pendingSync, syncVol{f: vf, tmp: vols[i].tmp})
			}
		} else if cl := vf.Close(); ce == nil {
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
	if syncFiles {
		for _, sv := range pendingSync {
			if e := check(ctx); e != nil {
				return e
			}
			if e := faw4SyncTempFile(sv.f, "volume", sv.tmp); e != nil {
				return e
			}
			if e := sv.f.Close(); e != nil {
				return e
			}
		}
	}
	published := make([]string, 0, nVol)
	for i := range vols {
		if e := check(ctx); e != nil {
			for _, p := range published {
				os.Remove(p)
			}
			return e
		}
		if faw4TestVolumePublishHook != nil {
			if e := faw4TestVolumePublishHook(i); e != nil {
				for _, p := range published {
					os.Remove(p)
				}
				return e
			}
		}
		if e := publishFile(vols[i].tmp, vols[i].final); e != nil {
			// On Unix publishFile can fail after creating the hard link (e.g.
			// removing the temporary name failed). Remove the volume we just
			// created, but only if it is the same file as our temporary.
			if tf, te := os.Stat(vols[i].tmp); te == nil {
				if ff, fe := os.Stat(vols[i].final); fe == nil && os.SameFile(tf, ff) {
					os.Remove(vols[i].final)
				}
			}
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
