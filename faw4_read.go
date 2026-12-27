package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"engine"
	"fawusk/security/fawsecurity"
)

type faw4Parsed struct {
	header       faw4Header
	trailer      faw4Trailer
	cat          *faw4Catalogue
	cipher       *faw4Cipher
	blockOffsets []int64
}

func readFAW4Parsed(ctx context.Context, src *faw4Source, password string) (*faw4Parsed, error) {
	corrupt := errors.New("Повреждён архив FAW 4")
	total := src.Size()
	if total < faw4HeaderSize+faw4TrailerSize {
		return nil, corrupt
	}
	hdrRaw := make([]byte, faw4HeaderSize)
	if e := faw4ReadFullAt(src, hdrRaw, 0); e != nil {
		return nil, corrupt
	}
	var hdr faw4Header
	if e := hdr.parse(hdrRaw); e != nil {
		return nil, e
	}
	trRaw := make([]byte, faw4TrailerSize)
	if e := faw4ReadFullAt(src, trRaw, total-faw4TrailerSize); e != nil {
		return nil, corrupt
	}
	var tr faw4Trailer
	if e := tr.parse(trRaw); e != nil {
		return nil, e
	}
	trailerOff := uint64(total - faw4TrailerSize)
	encrypted := hdr.Flags&faw4FlagEncrypted != 0
	hasRecFlag := hdr.Flags&faw4FlagRecovery != 0
	if (tr.RecoveryStored > 0) != hasRecFlag {
		return nil, corrupt
	}
	var protectedEnd uint64
	if tr.RecoveryStored > 0 {
		if tr.RecoveryOffset < faw4HeaderSize || tr.RecoveryOffset > trailerOff || tr.RecoveryStored > trailerOff-tr.RecoveryOffset || tr.RecoveryOffset+tr.RecoveryStored != trailerOff {
			return nil, corrupt
		}
		protectedEnd = tr.RecoveryOffset
	} else {
		if tr.RecoveryOffset != 0 {
			return nil, corrupt
		}
		protectedEnd = trailerOff
	}
	if tr.CatalogueStored > faw4CatalogueLimit+16 {
		return nil, corrupt
	}
	if encrypted && tr.CatalogueStored <= 16 {
		return nil, corrupt
	}
	if tr.CatalogueOffset < faw4HeaderSize || tr.CatalogueOffset > protectedEnd || tr.CatalogueStored > protectedEnd-tr.CatalogueOffset || tr.CatalogueOffset+tr.CatalogueStored != protectedEnd {
		return nil, corrupt
	}
	if encrypted && password == "" {
		return nil, errArchivePasswordRequired
	}
	catStored := make([]byte, int(tr.CatalogueStored))
	if e := faw4ReadFullAt(src, catStored, int64(tr.CatalogueOffset)); e != nil {
		return nil, corrupt
	}
	d := sha256.New()
	d.Write(hdrRaw)
	d.Write(catStored)
	d.Write(trRaw[:64])
	if !equalBytes(d.Sum(nil), trRaw[64:96]) {
		return nil, errors.New("Повреждён каталог FAW 4")
	}
	var cipher *faw4Cipher
	payload := catStored
	if encrypted {
		c, e := newFAW4Cipher(password, hdr.Salt[:], int(hdr.KDFIterations), hdr.BaseNonce)
		if e != nil {
			return nil, e
		}
		plain, e := c.openFrame(hdrRaw, faw4FrameCatalogue, faw4CatalogueCounter, catStored)
		if e != nil {
			return nil, errWrongArchivePassword
		}
		cipher = c
		payload = plain
	}
	var rawCat []byte
	switch tr.CatalogueCodec {
	case 0:
		rawCat = payload
	case 1:
		out, e := engine.ZstdDecodeAll(payload, make([]byte, 0, min(len(payload)*2, 4<<20)), engine.ZstdDecodeOptions{MaxWindow: 8 << 20, MaxMemory: faw4CatalogueLimit, LowMem: true})
		if e != nil || len(out) > faw4CatalogueLimit {
			return nil, errors.New("Повреждён каталог FAW 4")
		}
		rawCat = out
	default:
		return nil, corrupt
	}
	if len(rawCat) > faw4CatalogueLimit {
		return nil, errors.New("Повреждён каталог FAW 4")
	}
	cat, e := decodeFAW4Catalogue(rawCat, hdr.BlockSize, encrypted)
	clear(rawCat)
	clear(payload)
	clear(catStored)
	if e != nil {
		return nil, e
	}
	offsets := make([]int64, len(cat.Blocks))
	pos := int64(faw4HeaderSize)
	for i, b := range cat.Blocks {
		if uint64(pos) > tr.CatalogueOffset || b.Stored > tr.CatalogueOffset-uint64(pos) {
			return nil, corrupt
		}
		offsets[i] = pos
		pos += int64(b.Stored)
	}
	if pos != int64(tr.CatalogueOffset) {
		return nil, errors.New("Повреждён каталог FAW 4")
	}
	return &faw4Parsed{header: hdr, trailer: tr, cat: cat, cipher: cipher, blockOffsets: offsets}, nil
}

func decodeFAW4Block(parsed *faw4Parsed, src *faw4Source, gi int) ([]byte, error) {
	corrupt := errors.New("Повреждён блок FAW 4")
	if parsed == nil || gi < 0 || gi >= len(parsed.cat.Blocks) || gi >= len(parsed.blockOffsets) {
		return nil, corrupt
	}
	b := parsed.cat.Blocks[gi]
	if b.Stored == 0 || b.Stored > uint64(parsed.header.BlockSize)+16 {
		return nil, corrupt
	}
	stored := make([]byte, int(b.Stored))
	if e := faw4ReadFullAt(src, stored, parsed.blockOffsets[gi]); e != nil {
		return nil, corrupt
	}
	payload := stored
	if parsed.cipher != nil {
		plain, e := parsed.cipher.openFrame(parsed.header.raw[:], faw4FrameData, uint32(gi), stored)
		if e != nil {
			return nil, corrupt
		}
		payload = plain
	}
	var raw []byte
	switch b.Codec {
	case faw4CodecRaw:
		if uint64(len(payload)) != b.Raw {
			return nil, corrupt
		}
		raw = payload
	case faw4CodecZstd:
		if b.Raw == 0 || b.Raw > uint64(parsed.header.BlockSize) {
			return nil, corrupt
		}
		out, e := engine.ZstdDecodeAll(payload, make([]byte, 0, int(b.Raw)), engine.ZstdDecodeOptions{MaxWindow: uint64(parsed.header.BlockSize), MaxMemory: b.Raw, LowMem: true})
		if payload != nil {
			clear(payload)
		}
		if e != nil || uint64(len(out)) != b.Raw {
			return nil, corrupt
		}
		raw = out
	case faw4CodecXZ:
		if b.Raw == 0 || b.Raw > uint64(parsed.header.BlockSize) {
			return nil, corrupt
		}
		xr, e := engine.NewXZReaderOptions(bytes.NewReader(payload), engine.XZOptions{MaxMemory: uint64(parsed.header.BlockSize)})
		if e != nil {
			if payload != nil {
				clear(payload)
			}
			return nil, corrupt
		}
		out, e := io.ReadAll(io.LimitReader(xr, int64(b.Raw)+1))
		if payload != nil {
			clear(payload)
		}
		if e != nil || uint64(len(out)) != b.Raw {
			return nil, corrupt
		}
		raw = out
	default:
		return nil, corrupt
	}
	if sha256.Sum256(raw) != b.Hash {
		return nil, corrupt
	}
	return raw, nil
}

func faw4ValidStamp(stamp int64) bool {
	return stamp >= 0 && stamp <= 253402300799
}

type faw4ModeApply struct {
	name string
	mode os.FileMode
	dir  bool
}

func faw4ApplyModes(sink *extractionSink, modes []faw4ModeApply) {
	if sink == nil || sink.stage == "" || len(modes) == 0 {
		return
	}
	var files, dirs []faw4ModeApply
	for _, m := range modes {
		if m.dir {
			dirs = append(dirs, m)
		} else {
			files = append(files, m)
		}
	}
	sort.SliceStable(dirs, func(i, j int) bool {
		return strings.Count(dirs[i].name, "/") > strings.Count(dirs[j].name, "/")
	})
	for _, m := range files {
		faw4ChmodOne(sink, m)
	}
	for _, m := range dirs {
		faw4ChmodOne(sink, m)
	}
}

func faw4ChmodPath(full string, mode os.FileMode) {
	mode &^= os.ModeSetuid | os.ModeSetgid
	if runtime.GOOS == "windows" && mode&0200 != 0 {
		// Freshly created files/directories are already writable; Go's
		// Windows chmod only toggles the read-only attribute.
		return
	}
	_ = os.Chmod(full, mode)
}

func faw4ChmodOne(sink *extractionSink, m faw4ModeApply) {
	if sink.selected != "" && sink.selected != m.name {
		return
	}
	if !sink.filter.matches(m.name, false) {
		return
	}
	full := filepath.Join(sink.stage, filepath.FromSlash(m.name))
	faw4ChmodPath(full, m.mode)
}

func faw4ExtractSymlink(sink *extractionSink, name, target string) error {
	if (sink.security != nil || entryFactory(sink.ctx) != nil) && fawsecurity.UnsafePath(name) {
		return errors.New(faw4Tr("CustomAV Faw Edition: опасное имя файла"))
	}
	if sink.security != nil {
		sink.security.nameSignals(name)
	}
	if entryFactory(sink.ctx) != nil {
		return nil
	}
	if sink.stage == "" || sink.selected != "" || !sink.filter.matches(name, true) {
		return nil
	}
	if e := validateFAW4SymlinkTarget(name, target); e != nil {
		return e
	}
	if runtime.GOOS == "windows" {
		// Creating symlinks on Windows needs privileges; skip safely.
		return nil
	}
	full := filepath.Join(sink.stage, filepath.FromSlash(name))
	if e := os.MkdirAll(filepath.Dir(full), 0700); e != nil {
		return e
	}
	// Best-effort: an existing path or unsupported filesystem skips the link.
	_ = os.Symlink(filepath.FromSlash(target), full)
	return nil
}

const faw4ExtractParallelFileMax = 4 << 20

func faw4ExtractWorkers() int {
	s := currentSettings()
	cpu := effectiveCPU(s, runtime.GOMAXPROCS(0))
	if cpu < 1 {
		cpu = 1
	}
	mem := max(2, (s.MemoryMiB-128)/64)
	w := min(cpu, 2, mem)
	if w < 1 {
		w = 1
	}
	return w
}

// faw4TestCreateHook / faw4TestWriteHook let tests inject stage file
// creation/write failures (disk-full, mid-extraction cancellation) without
// changing the production path; they are nil outside tests.
var faw4TestCreateHook func(full string) error
var faw4TestWriteHook func() error

type faw4FastWriteJob struct {
	full     string
	stage    faw4StageHandle
	hasStage bool
	data     []byte
	segs     [][]byte
	hash     [32]byte
	hasTime  bool
	modTime  time.Time
	mode     os.FileMode
	chmod    bool
	pool     chan []byte
	hashPool chan faw4HashJob
}

type faw4HashJob struct {
	data []byte
	segs [][]byte
	want [32]byte
}

type faw4PreOpenJob struct {
	full string
	ch   chan faw4OpenResult
}

type faw4OpenResult struct {
	st  faw4StageHandle
	err error
}

func faw4FastReturnBuf(pool chan []byte, data []byte) {
	if pool != nil && cap(data) > 0 && cap(data) <= faw4ExtractParallelFileMax {
		select {
		case pool <- data[:0]:
		default:
		}
	}
}

type faw4FinishJob struct {
	stage    faw4StageHandle
	full     string
	data     []byte
	segs     [][]byte
	hash     [32]byte
	hasTime  bool
	modTime  time.Time
	mode     os.FileMode
	chmod    bool
	pool     chan []byte
	hashPool chan faw4HashJob
}

func faw4FastOpenWrite(job faw4FastWriteJob) (faw4StageHandle, error) {
	if job.hasStage {
		if e := faw4StageWrite(job.stage, job.segs, job.data); e != nil {
			faw4StageClose(job.stage)
			return faw4StageHandle{}, e
		}
		return job.stage, nil
	}
	st, e := faw4StageCreate(job.full)
	if e != nil {
		return faw4StageHandle{}, e
	}
	if e := faw4StageWrite(st, job.segs, job.data); e != nil {
		faw4StageClose(st)
		return faw4StageHandle{}, e
	}
	return st, nil
}

func faw4FinishWrite(job faw4FinishJob) {
	faw4StageFinish(job.stage, job.full, job.hasTime, job.modTime, job.mode, job.chmod)
}

func faw4HashData(data []byte, want [32]byte) error {
	got := sha256.Sum256(data)
	if !equalBytes(got[:], want[:]) {
		return errors.New(faw4Tr("SHA-256 файла не совпадает"))
	}
	return nil
}

func faw4HashSegs(segs [][]byte, want [32]byte) error {
	h := sha256.New()
	for _, s := range segs {
		if len(s) > 0 {
			h.Write(s)
		}
	}
	if !equalBytes(h.Sum(nil), want[:]) {
		return errors.New(faw4Tr("SHA-256 файла не совпадает"))
	}
	return nil
}

func faw4HashAny(data []byte, segs [][]byte, want [32]byte) error {
	switch len(segs) {
	case 0:
		return faw4HashData(data, want)
	case 1:
		return faw4HashData(segs[0], want)
	default:
		return faw4HashSegs(segs, want)
	}
}

// faw4WalkExtractFast extracts an ordinary archive (no selection, filter,
// security hook or entry factory) with parallel per-file create/write/hash/
// timestamp/chmod workers while blocks are decoded and read ahead. Blocks are
// still verified by the prefetcher and files are verified before publishing;
// all writes occur inside the private staging directory, so any error leaves
// the destination untouched.

func faw4EnsureStageParent(made map[string]bool, full string) error {
	dir := filepath.Dir(full)
	if made[dir] {
		return nil
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	made[dir] = true
	return nil
}

func faw4InterleaveExtractFiles(files []faw4Entry) []int {
	var small, large []int
	for i := range files {
		if files[i].Size <= 64<<10 {
			small = append(small, i)
		} else {
			large = append(large, i)
		}
	}
	order := make([]int, 0, len(files))
	if len(small) == 0 || len(large) == 0 {
		for i := range files {
			order = append(order, i)
		}
		return order
	}
	si := 0
	for li, idx := range large {
		order = append(order, idx)
		target := (li + 1) * len(small) / len(large)
		for si < target {
			order = append(order, small[si])
			si++
		}
	}
	order = append(order, small[si:]...)
	return order
}

// faw4WalkExtractCached extracts archives whose decoded blocks fit in memory
// (<=64 MiB, all files <= parallel buffer max) with all blocks decoded in
// parallel first, then regular files written in a deterministic interleaved
// order. Interleaving tiny files between larger ones avoids bursts of
// thousands of small file creations and keeps AV/filesystem latency smooth.
func faw4WalkExtractCached(ctx context.Context, parsed *faw4Parsed, sink *extractionSink, progress report, loadBlock func(int) ([]byte, error)) error {
	total := parsed.cat.Total
	bs := uint64(parsed.header.BlockSize)
	nBlocks := len(parsed.cat.Blocks)
	rawBlocks := make([][]byte, nBlocks)
	defer func() {
		if len(rawBlocks) <= 1 {
			for i := range rawBlocks {
				if rawBlocks[i] != nil {
					clear(rawBlocks[i])
					rawBlocks[i] = nil
				}
			}
			return
		}
		nw := min(len(rawBlocks), 8)
		var cwg sync.WaitGroup
		for w := 0; w < nw; w++ {
			cwg.Add(1)
			go func(start int) {
				defer cwg.Done()
				for i := start; i < len(rawBlocks); i += nw {
					if rawBlocks[i] != nil {
						clear(rawBlocks[i])
						rawBlocks[i] = nil
					}
				}
			}(w)
		}
		cwg.Wait()
	}()
	emitWorkProgress(ctx, "read", 0, int64(total))
	var files []faw4Entry
	var modes []faw4ModeApply
	dirsMade := map[string]bool{}
	for _, a := range parsed.cat.Entries {
		if e := check(ctx); e != nil {
			return e
		}
		if !a.Directory {
			continue
		}
		if e := sink.directory(a.Name); e != nil {
			return e
		}
		if a.DateKnown && faw4ValidStamp(a.Modified) {
			sink.directoryTimestamp(a.Name, time.Unix(a.Modified, 0))
		}
		if a.Mode != 0 {
			modes = append(modes, faw4ModeApply{name: a.Name, mode: faw4FileMode(a.Mode), dir: true})
		}
	}
	for _, a := range parsed.cat.Entries {
		if e := check(ctx); e != nil {
			return e
		}
		if a.Symlink {
			if e := faw4ExtractSymlink(sink, a.Name, a.Link); e != nil {
				return e
			}
		}
	}
	for _, a := range parsed.cat.Entries {
		if e := check(ctx); e != nil {
			return e
		}
		if a.Directory || a.Symlink {
			continue
		}
		full := filepath.Join(sink.stage, filepath.FromSlash(a.Name))
		if e := faw4EnsureStageParent(dirsMade, full); e != nil {
			return e
		}
		files = append(files, a)
	}
	order := faw4InterleaveExtractFiles(files)
	writeWorkers := faw4ExtractWorkers()
	window := 32
	fastCtx, cancelFast := context.WithCancel(ctx)
	openWindow := 64
	openWorkers := min(4, max(2, writeWorkers*2))
	openJobs := make(chan faw4PreOpenJob, openWindow)
	openChs := make([]chan faw4OpenResult, len(order))
	var owg sync.WaitGroup
	for w := 0; w < openWorkers; w++ {
		owg.Add(1)
		go func() {
			defer owg.Done()
			for oj := range openJobs {
				var r faw4OpenResult
				if fastCtx.Err() != nil {
					r.err = fastCtx.Err()
				} else {
					r.st, r.err = faw4StageCreate(oj.full)
				}
				oj.ch <- r
			}
		}()
	}
	nextOpen := 0
	openInFlight := 0
	scheduleOpen := func() {
		for openInFlight < openWindow && nextOpen < len(order) {
			oi := nextOpen
			a := files[order[oi]]
			ch := make(chan faw4OpenResult, 1)
			openChs[oi] = ch
			openJobs <- faw4PreOpenJob{full: filepath.Join(sink.stage, filepath.FromSlash(a.Name)), ch: ch}
			nextOpen++
			openInFlight++
		}
	}
	scheduleOpen()
	jobs := make(chan faw4FastWriteJob, window)
	finishJobs := make(chan faw4FinishJob, window+writeWorkers+8)
	hashJobs := make(chan faw4HashJob, window+writeWorkers+8)
	doneCh := make(chan error, window+writeWorkers*3+8)
	bufPool := make(chan []byte, window+writeWorkers*2+8)
	var hwg sync.WaitGroup
	hashWorkers := 1
	for w := 0; w < hashWorkers; w++ {
		hwg.Add(1)
		go func() {
			defer hwg.Done()
			for hj := range hashJobs {
				var e error
				if fastCtx.Err() != nil {
					e = fastCtx.Err()
				} else {
					e = faw4HashAny(hj.data, hj.segs, hj.want)
				}
				faw4FastReturnBuf(bufPool, hj.data)
				doneCh <- e
			}
		}()
	}
	finishJobsLocal := finishJobs
	hashJobsLocal := hashJobs
	var fwg sync.WaitGroup
	finishWorkers := min(2, writeWorkers)
	for w := 0; w < finishWorkers; w++ {
		fwg.Add(1)
		go func() {
			defer fwg.Done()
			for fj := range finishJobsLocal {
				if fastCtx.Err() != nil {
					faw4StageClose(fj.stage)
					faw4FastReturnBuf(bufPool, fj.data)
					doneCh <- fastCtx.Err()
					continue
				}
				faw4FinishWrite(fj)
				hashJobsLocal <- faw4HashJob{data: fj.data, segs: fj.segs, want: fj.hash}
			}
		}()
	}
	var wg sync.WaitGroup
	for w := 0; w < writeWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if fastCtx.Err() != nil {
					if job.hasStage {
						faw4StageClose(job.stage)
					}
					faw4FastReturnBuf(bufPool, job.data)
					doneCh <- fastCtx.Err()
					continue
				}
				st, e := faw4FastOpenWrite(job)
				if e != nil {
					faw4FastReturnBuf(bufPool, job.data)
					doneCh <- e
					continue
				}
				finishJobsLocal <- faw4FinishJob{
					stage: st, full: job.full, data: job.data, segs: job.segs, hash: job.hash,
					hasTime: job.hasTime, modTime: job.modTime, mode: job.mode,
					chmod: job.chmod, pool: bufPool, hashPool: hashJobsLocal,
				}
			}
		}()
	}
	started := true
	closeWorkers := func() {
		if started {
			started = false
			cancelFast()
			close(jobs)
			wg.Wait()
			close(finishJobsLocal)
			fwg.Wait()
			close(hashJobsLocal)
			hwg.Wait()
			close(openJobs)
			owg.Wait()
			for _, ch := range openChs {
				if ch == nil {
					continue
				}
				r := <-ch
				if r.err == nil {
					faw4StageClose(r.st)
				}
			}
		}
	}
	defer closeWorkers()
	if nBlocks > 0 {
		raw, e := loadBlock(0)
		if e != nil {
			return e
		}
		rawBlocks[0] = raw
	}
	inFlight := 0
	var done uint64
	var lastProgress time.Time
	for oi, idx := range order {
		a := files[idx]
		if e := check(ctx); e != nil {
			return e
		}
		for inFlight >= window {
			e := <-doneCh
			inFlight--
			if e != nil {
				return e
			}
		}
		var segs [][]byte
		cursor := a.Start
		left := a.Size
		for left > 0 {
			gi := int(cursor / bs)
			if gi < 0 || gi >= nBlocks {
				return errors.New("Повреждён блок FAW 4")
			}
			if rawBlocks[gi] == nil {
				raw, e := loadBlock(gi)
				if e != nil {
					return e
				}
				rawBlocks[gi] = raw
			}
			raw := rawBlocks[gi]
			off := int(cursor % bs)
			if off >= len(raw) {
				return errors.New("Повреждён блок FAW 4")
			}
			n := len(raw) - off
			if uint64(n) > left {
				n = int(left)
			}
			if n > 0 {
				segs = append(segs, raw[off:off+n])
			}
			cursor += uint64(n)
			left -= uint64(n)
			done += uint64(n)
			if time.Since(lastProgress) >= 120*time.Millisecond || done == total {
				emitWorkProgress(ctx, "read", int64(done), int64(total))
				progress(int(done*99/max(uint64(1), total)), faw4Tr("Распаковка: ")+a.Name)
				lastProgress = time.Now()
			}
		}
		hasTime := a.DateKnown && faw4ValidStamp(a.Modified)
		var modTime time.Time
		if hasTime {
			modTime = time.Unix(a.Modified, 0)
		}
		full := filepath.Join(sink.stage, filepath.FromSlash(a.Name))
		ores := <-openChs[oi]
		openChs[oi] = nil
		openInFlight--
		if ores.err != nil {
			return ores.err
		}
		scheduleOpen()
		jobs <- faw4FastWriteJob{
			full: full, stage: ores.st, hasStage: true, segs: segs, hash: a.Hash, hasTime: hasTime, modTime: modTime,
			mode: faw4FileMode(a.Mode), chmod: a.Mode != 0, pool: bufPool, hashPool: hashJobsLocal,
		}
		inFlight++
	}
	var firstErr error
	for inFlight > 0 {
		e := <-doneCh
		inFlight--
		if firstErr == nil && e != nil {
			firstErr = e
		}
	}
	closeWorkers()
	if firstErr != nil {
		return firstErr
	}
	faw4ApplyModes(sink, modes)
	return sink.publish(ctx)
}

func faw4WalkExtractFast(ctx context.Context, parsed *faw4Parsed, sink *extractionSink, progress report, loadBlock func(int) ([]byte, error)) error {
	writeWorkers := faw4ExtractWorkers()
	window := writeWorkers * 2
	if window < 16 {
		window = 16
	}
	if window > 32 {
		window = 32
	}
	fastCtx, cancelFast := context.WithCancel(ctx)
	defer cancelFast()
	jobs := make(chan faw4FastWriteJob, window)
	finishJobs := make(chan faw4FinishJob, window+writeWorkers+8)
	doneCh := make(chan error, window+writeWorkers*3+8)
	bufPool := make(chan []byte, window+writeWorkers*2+8)
	var hashJobs chan faw4HashJob
	var hwg sync.WaitGroup
	if parsed.cat.Total >= 256<<10 && writeWorkers > 1 {
		hashJobs = make(chan faw4HashJob, window+writeWorkers*2+8)
		for w := 0; w < 1; w++ {
			hwg.Add(1)
			go func() {
				defer hwg.Done()
				for hj := range hashJobs {
					var e error
					if fastCtx.Err() != nil {
						e = fastCtx.Err()
					} else {
						e = faw4HashAny(hj.data, hj.segs, hj.want)
					}
					faw4FastReturnBuf(bufPool, hj.data)
					doneCh <- e
				}
			}()
		}
	}
	// Finish workers apply timestamp/chmod, close the file and hand the
	// buffer to the hash pool, so open/write workers can immediately start
	// the next file while metadata/close/hash run in parallel.
	var fwg sync.WaitGroup
	for w := 0; w < 1; w++ {
		fwg.Add(1)
		go func() {
			defer fwg.Done()
			for fj := range finishJobs {
				if fastCtx.Err() != nil {
					faw4StageClose(fj.stage)
					faw4FastReturnBuf(bufPool, fj.data)
					doneCh <- fastCtx.Err()
					continue
				}
				faw4FinishWrite(fj)
				if fj.hashPool != nil {
					fj.hashPool <- faw4HashJob{data: fj.data, segs: fj.segs, want: fj.hash}
				} else {
					e := faw4HashAny(fj.data, fj.segs, fj.hash)
					faw4FastReturnBuf(bufPool, fj.data)
					doneCh <- e
				}
			}
		}()
	}
	var wg sync.WaitGroup
	for w := 0; w < writeWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if fastCtx.Err() != nil {
					if job.hasStage {
						faw4StageClose(job.stage)
					}
					faw4FastReturnBuf(bufPool, job.data)
					doneCh <- fastCtx.Err()
					continue
				}
				st, e := faw4FastOpenWrite(job)
				if e != nil {
					faw4FastReturnBuf(bufPool, job.data)
					doneCh <- e
					continue
				}
				finishJobs <- faw4FinishJob{
					stage: st, full: job.full, data: job.data, segs: job.segs, hash: job.hash,
					hasTime: job.hasTime, modTime: job.modTime, mode: job.mode,
					chmod: job.chmod, pool: bufPool, hashPool: job.hashPool,
				}
			}
		}()
	}
	started := true
	closeWorkers := func() {
		if started {
			started = false
			close(jobs)
			wg.Wait()
			close(finishJobs)
			fwg.Wait()
			if hashJobs != nil {
				close(hashJobs)
				hwg.Wait()
			}
		}
	}
	defer func() {
		cancelFast()
		closeWorkers()
	}()

	madeDirs := map[string]bool{}
	ensureParent := func(full string) error {
		dir := filepath.Dir(full)
		if madeDirs[dir] {
			return nil
		}
		if e := os.MkdirAll(dir, 0700); e != nil {
			return e
		}
		madeDirs[dir] = true
		return nil
	}
	var modes []faw4ModeApply
	var done uint64
	var lastProgress time.Time
	inFlight := 0
	firstErr := error(nil)
	// Backpressure: keep at most window jobs/buffers in flight.
	waitSlot := func() error {
		for inFlight >= window {
			e := <-doneCh
			inFlight--
			if e != nil {
				return e
			}
		}
		return nil
	}

	markProgress := func(name string) {
		if time.Since(lastProgress) >= 120*time.Millisecond || done == parsed.cat.Total {
			emitWorkProgress(ctx, "read", int64(done), int64(parsed.cat.Total))
			progress(int(done*99/max(uint64(1), parsed.cat.Total)), faw4Tr("Распаковка: ")+name)
			lastProgress = time.Now()
		}
	}

	for _, a := range parsed.cat.Entries {
		if e := check(ctx); e != nil {
			firstErr = e
			break
		}
		if a.Directory {
			if e := sink.directory(a.Name); e != nil {
				firstErr = e
				break
			}
			if a.DateKnown && faw4ValidStamp(a.Modified) {
				sink.directoryTimestamp(a.Name, time.Unix(a.Modified, 0))
			}
			if a.Mode != 0 {
				modes = append(modes, faw4ModeApply{name: a.Name, mode: faw4FileMode(a.Mode), dir: true})
			}
			continue
		}
		if a.Symlink {
			if e := faw4ExtractSymlink(sink, a.Name, a.Link); e != nil {
				firstErr = e
				break
			}
			continue
		}
		if a.Size > faw4ExtractParallelFileMax {
			// Large files stream on the main goroutine (no whole-file buffer).
			w, e := sink.file(a.Name)
			if e != nil {
				firstErr = e
				break
			}
			hash := sha256.New()
			cursor, left := a.Start, a.Size
			blockSize := uint64(parsed.header.BlockSize)
			for left > 0 && e == nil {
				if e = check(ctx); e != nil {
					break
				}
				gi := int(cursor / blockSize)
				var raw []byte
				raw, e = loadBlock(gi)
				if e != nil {
					break
				}
				offset := cursor % blockSize
				if offset >= uint64(len(raw)) {
					e = errors.New("Повреждён блок FAW 4")
					break
				}
				n := uint64(len(raw)) - offset
				if n > left {
					n = left
				}
				b := raw[offset : offset+n]
				var nw int
				if nw, e = w.Write(b); e != nil {
					break
				}
				if uint64(nw) != n {
					e = io.ErrShortWrite
					break
				}
				hash.Write(b)
				cursor += n
				left -= n
				done += n
				markProgress(a.Name)
			}
			w.Close()
			if e == nil && !equalBytes(hash.Sum(nil), a.Hash[:]) {
				e = errors.New(faw4Tr("SHA-256 файла не совпадает"))
			}
			if e != nil {
				firstErr = e
				break
			}
			if a.DateKnown && faw4ValidStamp(a.Modified) {
				t := time.Unix(a.Modified, 0)
				_ = os.Chtimes(filepath.Join(sink.stage, filepath.FromSlash(a.Name)), t, t)
			}
			if a.Mode != 0 {
				faw4ChmodPath(filepath.Join(sink.stage, filepath.FromSlash(a.Name)), faw4FileMode(a.Mode))
			}
			continue
		}
		if e := waitSlot(); e != nil {
			firstErr = e
			break
		}
		full := filepath.Join(sink.stage, filepath.FromSlash(a.Name))
		if e := ensureParent(full); e != nil {
			firstErr = e
			break
		}
		size := int(a.Size)
		var data []byte
		select {
		case b := <-bufPool:
			if cap(b) >= size {
				data = b[:size]
			} else {
				data = make([]byte, size)
			}
		default:
			data = make([]byte, size)
		}
		cursor, left := a.Start, a.Size
		blockSize := uint64(parsed.header.BlockSize)
		pos := 0
		var readErr error
		for left > 0 {
			if readErr = check(ctx); readErr != nil {
				break
			}
			gi := int(cursor / blockSize)
			raw, e := loadBlock(gi)
			if e != nil {
				readErr = e
				break
			}
			offset := cursor % blockSize
			if offset >= uint64(len(raw)) {
				readErr = errors.New("Повреждён блок FAW 4")
				break
			}
			n := uint64(len(raw)) - offset
			if n > left {
				n = left
			}
			copy(data[pos:pos+int(n)], raw[offset:offset+n])
			pos += int(n)
			cursor += n
			left -= n
			done += n
			markProgress(a.Name)
		}
		if readErr != nil {
			faw4FastReturnBuf(bufPool, data)
			firstErr = readErr
			break
		}
		hasTime := a.DateKnown && faw4ValidStamp(a.Modified)
		var modTime time.Time
		if hasTime {
			modTime = time.Unix(a.Modified, 0)
		}
		jobs <- faw4FastWriteJob{
			full:     full,
			data:     data,
			hash:     a.Hash,
			hasTime:  hasTime,
			modTime:  modTime,
			mode:     faw4FileMode(a.Mode),
			chmod:    a.Mode != 0,
			pool:     bufPool,
			hashPool: hashJobs,
		}
		inFlight++
	}
	// Drain in-flight jobs. On an earlier error, cancel queued jobs and let
	// already running writers finish before the staging directory is removed.
	if firstErr != nil {
		cancelFast()
	}
	for inFlight > 0 {
		e := <-doneCh
		inFlight--
		if firstErr == nil && e != nil {
			firstErr = e
		}
	}
	closeWorkers()
	if firstErr != nil {
		return firstErr
	}
	faw4ApplyModes(sink, modes)
	if e := sink.publish(ctx); e != nil {
		return e
	}
	return nil
}

type faw4BlockValue struct {
	raw []byte
	err error
}

type faw4BlockFuture struct {
	done chan faw4BlockValue
}

// faw4BlockPrefetcher decodes blocks ahead of the sequential extractor on a
// bounded window (at most 48 MiB of raw blocks). Decoding, decompression and
// block SHA-256 verification run in parallel; files are still written and
// verified in catalogue order by the main goroutine.
type faw4BlockPrefetcher struct {
	ctx      context.Context
	parsed   *faw4Parsed
	src      *faw4Source
	ahead    int
	curIdx   int
	curRaw   []byte
	inflight map[int]*faw4BlockFuture
	priority []int
	done     []bool
	keep     bool
	wg       sync.WaitGroup
	closed   bool
}

// faw4PrefetchEnabled can be turned off by benchmarks/tests to compare
// serial block decoding with the bounded read-ahead pipeline.
var faw4PrefetchEnabled = true

func newFAW4BlockPrefetcher(ctx context.Context, parsed *faw4Parsed, src *faw4Source) *faw4BlockPrefetcher {
	p := &faw4BlockPrefetcher{ctx: ctx, parsed: parsed, src: src, curIdx: -1, inflight: map[int]*faw4BlockFuture{}}
	if !faw4PrefetchEnabled || parsed == nil || src == nil || len(parsed.cat.Blocks) <= 1 {
		return p
	}
	bs := int(parsed.header.BlockSize)
	parallel := (48 << 20) / max(1, bs)
	if parallel > 2 {
		parallel = 2
	}
	if parallel < 1 {
		parallel = 1
	}
	p.ahead = parallel - 1
	n := len(parsed.cat.Blocks)
	p.done = make([]bool, n)
	if p.ahead >= 1 && n > 1 {
		// Decode blocks that start many file entries first: a block holding
		// hundreds of tiny files is on the extraction critical path even if
		// it is late in the archive.
		weights := make([]int, n)
		bs := uint64(bs)
		for _, a := range parsed.cat.Entries {
			if a.Directory || a.Symlink || a.Size == 0 {
				continue
			}
			if gi := int(a.Start / bs); gi >= 0 && gi < n {
				weights[gi]++
			}
		}
		p.priority = make([]int, n)
		for i := range p.priority {
			p.priority[i] = i
		}
		sort.SliceStable(p.priority, func(i, j int) bool {
			a, b := p.priority[i], p.priority[j]
			if weights[a] != weights[b] {
				return weights[a] > weights[b]
			}
			return a < b
		})
	}
	return p
}

var faw4ExtractCacheLimit int64 = 64 << 20

func faw4CacheAllExtractEnabled(p *faw4Parsed) bool {
	if p == nil || p.cat.Total == 0 || p.cat.Total > uint64(faw4ExtractCacheLimit) {
		return false
	}
	return currentSettings().MemoryMiB >= 256
}

func (p *faw4BlockPrefetcher) Close() {
	if p == nil || p.closed {
		return
	}
	p.closed = true
	p.wg.Wait()
	for idx, f := range p.inflight {
		v := <-f.done
		if v.raw != nil {
			clear(v.raw)
		}
		delete(p.inflight, idx)
	}
	if !p.keep && p.curRaw != nil {
		clear(p.curRaw)
		p.curRaw = nil
	}
	p.curIdx = -1
}

func (p *faw4BlockPrefetcher) setCurrent(gi int, raw []byte) {
	if p.curRaw != nil && p.curIdx != gi && !p.keep {
		clear(p.curRaw)
	}
	p.curIdx = gi
	p.curRaw = raw
	if gi >= 0 && gi < len(p.done) {
		p.done[gi] = true
	}
}

func (p *faw4BlockPrefetcher) start(idx int) *faw4BlockFuture {
	fut := &faw4BlockFuture{done: make(chan faw4BlockValue, 1)}
	p.inflight[idx] = fut
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		if p.ctx != nil {
			if e := p.ctx.Err(); e != nil {
				fut.done <- faw4BlockValue{err: e}
				return
			}
		}
		raw, err := decodeFAW4Block(p.parsed, p.src, idx)
		fut.done <- faw4BlockValue{raw: raw, err: err}
	}()
	return fut
}

func (p *faw4BlockPrefetcher) schedule(from int) {
	if p.closed || p.ahead <= 0 {
		return
	}
	if len(p.priority) == 0 {
		limit := from + p.ahead
		if limit >= len(p.parsed.cat.Blocks) {
			limit = len(p.parsed.cat.Blocks) - 1
		}
		for j := from + 1; j <= limit; j++ {
			if j == p.curIdx || p.done[j] {
				continue
			}
			if _, ok := p.inflight[j]; ok {
				continue
			}
			p.start(j)
		}
		return
	}
	for len(p.inflight) < p.ahead {
		next := -1
		for _, idx := range p.priority {
			if idx == from || idx == p.curIdx || p.done[idx] {
				continue
			}
			if _, ok := p.inflight[idx]; ok {
				continue
			}
			next = idx
			break
		}
		if next < 0 {
			return
		}
		p.start(next)
	}
}

func (p *faw4BlockPrefetcher) get(gi int) ([]byte, error) {
	corrupt := errors.New("Повреждён блок FAW 4")
	if p == nil || p.parsed == nil || p.src == nil || gi < 0 || gi >= len(p.parsed.cat.Blocks) {
		return nil, corrupt
	}
	if gi == p.curIdx && p.curRaw != nil {
		return p.curRaw, nil
	}
	var raw []byte
	if fut, ok := p.inflight[gi]; ok {
		v := <-fut.done
		delete(p.inflight, gi)
		if v.err != nil {
			return nil, v.err
		}
		raw = v.raw
		p.setCurrent(gi, raw)
		p.schedule(gi)
		return p.curRaw, nil
	}
	if p.ahead <= 0 || p.closed {
		var e error
		raw, e = decodeFAW4Block(p.parsed, p.src, gi)
		if e != nil {
			return nil, e
		}
		p.setCurrent(gi, raw)
		return p.curRaw, nil
	}
	// Start the prioritised read-ahead window before decoding this block
	// synchronously on the main goroutine (block 0 / a skipped block).
	p.schedule(gi)
	var e error
	raw, e = decodeFAW4Block(p.parsed, p.src, gi)
	if e != nil {
		return nil, e
	}
	p.setCurrent(gi, raw)
	return p.curRaw, nil
}

func walkFAW4(ctx context.Context, p, dest string, progress report, visit entryVisitor) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if progress == nil {
		progress = func(int, string) {}
	}
	password := faw4OptionsFrom(ctx).Password
	var repairTries int
	var src *faw4Source
	var parsed *faw4Parsed
	var pref *faw4BlockPrefetcher
	openParsed := func() (*faw4Source, *faw4Parsed, error) {
		s, e := openFAW4Source(p)
		if e != nil {
			return nil, nil, e
		}
		pr, e := readFAW4Parsed(ctx, s, password)
		if e != nil {
			s.Close()
			return nil, nil, e
		}
		return s, pr, nil
	}
	var e error
	src, parsed, e = openParsed()
	if e != nil {
		if ctx.Err() == nil && !errors.Is(e, errArchivePasswordRequired) && !errors.Is(e, errWrongArchivePassword) {
			if _, re := faw4RepairArchive(ctx, p); re == nil && ctx.Err() == nil {
				repairTries++
				src, parsed, e = openParsed()
			}
		}
		if e != nil {
			return e
		}
	}
	makePrefetch := func() *faw4BlockPrefetcher {
		pf := newFAW4BlockPrefetcher(ctx, parsed, src)
		pf.keep = faw4CacheAllExtractEnabled(parsed)
		if sel := selectedName(ctx); sel != "" {
			for _, a := range parsed.cat.Entries {
				if a.Name == sel {
					if a.Size <= uint64(parsed.header.BlockSize) {
						pf.ahead = 0
					}
					break
				}
			}
		}
		return pf
	}
	pref = makePrefetch()
	closePrefetch := func() {
		if pref != nil {
			pref.Close()
			pref = nil
		}
	}
	defer func() {
		closePrefetch()
		if src != nil {
			src.Close()
		}
	}()
	tryRepair := func() bool {
		if ctx.Err() != nil || repairTries >= 4 {
			return false
		}
		repairTries++
		closePrefetch()
		if src != nil {
			src.Close()
			src = nil
		}
		_, re := faw4RepairArchive(ctx, p)
		if re != nil || ctx.Err() != nil {
			return false
		}
		ns, np, oe := openParsed()
		if oe != nil {
			return false
		}
		src, parsed = ns, np
		pref = makePrefetch()
		return true
	}

	if avFromContext(ctx) != nil || entryFactory(ctx) != nil {
		entries := make([]archiveEntry, 0, len(parsed.cat.Entries))
		for _, a := range parsed.cat.Entries {
			entries = append(entries, a.archiveEntry)
		}
		if e := validateEditionMetadata(entries); e != nil {
			return e
		}
	}
	if visit != nil {
		for _, a := range parsed.cat.Entries {
			visit(a.archiveEntry)
		}
	}
	if dest == "" && avFromContext(ctx) == nil && entryFactory(ctx) == nil {
		return nil
	}
	sink, e := newExtractionSink(ctx, dest)
	if e != nil {
		return e
	}
	defer sink.cleanup()
	sink.selected = selectedName(ctx)
	if sink.selected != "" {
		ok := false
		for _, a := range parsed.cat.Entries {
			if a.Name == sink.selected {
				if !a.Directory && !a.Symlink {
					if a.Size > previewLimit {
						return errors.New(faw4Tr("Просмотр ограничен 1 ГиБ"))
					}
					ok = true
				}
				break
			}
		}
		if !ok {
			return errors.New(faw4Tr("Файл отсутствует в архиве"))
		}
	}

	loadBlock := func(gi int) ([]byte, error) {
		var lastErr error
		for attempt := 0; attempt < 2; attempt++ {
			if e := check(ctx); e != nil {
				return nil, e
			}
			if parsed == nil || src == nil || pref == nil {
				if lastErr != nil {
					return nil, lastErr
				}
				return nil, errors.New("Повреждён блок FAW 4")
			}
			raw, e := pref.get(gi)
			if e == nil {
				return raw, nil
			}
			lastErr = e
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if attempt == 0 && tryRepair() {
				continue
			}
			return nil, e
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("Повреждён блок FAW 4")
	}

	if sink.stage != "" && sink.selected == "" && sink.filter == nil && sink.security == nil && entryFactory(ctx) == nil {
		if faw4CacheAllExtractEnabled(parsed) {
			return faw4WalkExtractCached(ctx, parsed, sink, progress, loadBlock)
		}
		return faw4WalkExtractFast(ctx, parsed, sink, progress, loadBlock)
	}
	emitWorkProgress(ctx, "read", 0, int64(parsed.cat.Total))
	var done uint64
	var lastProgress time.Time
	found := sink.selected == ""
	var modes []faw4ModeApply
	for _, a := range parsed.cat.Entries {
		if e := check(ctx); e != nil {
			return e
		}
		if sink.selected != "" && a.Name != sink.selected {
			continue
		}
		found = true
		if a.Directory {
			if e := sink.directory(a.Name); e != nil {
				return e
			}
			if a.DateKnown && faw4ValidStamp(a.Modified) {
				sink.directoryTimestamp(a.Name, time.Unix(a.Modified, 0))
			}
			if a.Mode != 0 {
				modes = append(modes, faw4ModeApply{name: a.Name, mode: faw4FileMode(a.Mode), dir: true})
			}
			continue
		}
		if a.Symlink {
			if e := faw4ExtractSymlink(sink, a.Name, a.Link); e != nil {
				return e
			}
			continue
		}
		w, e := sink.file(a.Name)
		if e != nil {
			return e
		}
		hash := sha256.New()
		e = func() error {
			defer w.Close()
			cursor, left := a.Start, a.Size
			blockSize := uint64(parsed.header.BlockSize)
			for left > 0 {
				if e := check(ctx); e != nil {
					return e
				}
				gi := int(cursor / blockSize)
				raw, e := loadBlock(gi)
				if e != nil {
					return e
				}
				offset := cursor % blockSize
				if offset >= uint64(len(raw)) {
					return errors.New("Повреждён блок FAW 4")
				}
				n := uint64(len(raw)) - offset
				if n > left {
					n = left
				}
				b := raw[offset : offset+n]
				if nw, e := w.Write(b); e != nil {
					return e
				} else if uint64(nw) != n {
					return io.ErrShortWrite
				}
				hash.Write(b)
				cursor += n
				left -= n
				done += n
				if time.Since(lastProgress) >= 120*time.Millisecond || done == parsed.cat.Total {
					emitWorkProgress(ctx, "read", int64(done), int64(parsed.cat.Total))
					progress(int(done*99/max(uint64(1), parsed.cat.Total)), faw4Tr("Распаковка: ")+a.Name)
					lastProgress = time.Now()
				}
			}
			if !equalBytes(hash.Sum(nil), a.Hash[:]) {
				return errors.New(faw4Tr("SHA-256 файла не совпадает"))
			}
			return nil
		}()
		if e != nil {
			return e
		}
		if a.DateKnown && faw4ValidStamp(a.Modified) {
			sink.timestamp(a.Name, time.Unix(a.Modified, 0))
		}
		if a.Mode != 0 {
			modes = append(modes, faw4ModeApply{name: a.Name, mode: faw4FileMode(a.Mode)})
		}
	}
	if !found {
		return errors.New(faw4Tr("Файл отсутствует в архиве"))
	}
	faw4ApplyModes(sink, modes)
	if e := sink.publish(ctx); e != nil {
		return e
	}
	return nil
}

// readFAW4Catalogue reads and validates only the catalogue (used by the
// CustomAV FAW-edition hash hook).
func readFAW4Catalogue(ctx context.Context, p string) (*faw4Catalogue, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	src, e := openFAW4Source(p)
	if e != nil {
		return nil, e
	}
	defer src.Close()
	parsed, e := readFAW4Parsed(ctx, src, faw4OptionsFrom(ctx).Password)
	if e != nil {
		return nil, e
	}
	return parsed.cat, nil
}

// archiveNeedsPassword reports whether p (or its .001 first volume) is an
// encrypted FAW 4 archive. It never prompts and never returns an error.
func archiveNeedsPassword(p string) bool {
	f, e := os.Open(faw4FirstInputFile(p))
	if e != nil {
		return false
	}
	defer f.Close()
	var h [14]byte
	n, _ := io.ReadFull(f, h[:])
	if n < 14 || !equalBytes(h[:8], fawMagic[:]) || binary.LittleEndian.Uint16(h[8:10]) != faw4Version {
		return false
	}
	return binary.LittleEndian.Uint16(h[12:14])&faw4FlagEncrypted != 0
}
