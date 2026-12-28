package faw4

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// faw4WalkExtractStream extracts archives that are too large (or when memory
// is too low) for the all-blocks cache. It keeps the bounded block prefetcher
// but otherwise uses the same native stage handles, pre-open pool, write
// workers, finish workers and hash worker as the cached path.
func faw4WalkExtractStream(ctx context.Context, parsed *faw4Parsed, sink extractionSink, progress report, loadBlock func(int) ([]byte, error)) error {
	total := parsed.cat.Total
	emitWorkProgress(ctx, "read", 0, int64(total))
	var files []faw4Entry
	var modes []faw4ModeApply
	madeDirs := map[string]bool{}
	for _, a := range parsed.cat.Entries {
		if e := check(ctx); e != nil {
			return e
		}
		if a.Directory {
			if e := sink.Directory(a.Name); e != nil {
				return e
			}
			if a.DateKnown && faw4ValidStamp(a.Modified) {
				sink.DirectoryTimestamp(a.Name, time.Unix(a.Modified, 0))
			}
			if a.Mode != 0 {
				modes = append(modes, faw4ModeApply{name: a.Name, mode: faw4FileMode(a.Mode), dir: true})
			}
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
		full := filepath.Join(sink.Stage(), filepath.FromSlash(a.Name))
		if e := faw4EnsureStageParent(madeDirs, full); e != nil {
			return e
		}
		files = append(files, a)
	}

	writeWorkers := faw4ExtractWorkers()
	window := writeWorkers * 2
	if window < 16 {
		window = 16
	}
	if window > 32 {
		window = 32
	}
	fastCtx, cancelFast := context.WithCancel(ctx)
	openWindow := 64
	openWorkers := min(4, max(2, writeWorkers*2))
	openJobs := make(chan faw4PreOpenJob, openWindow)
	openChs := make([]chan faw4OpenResult, len(files))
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
	order := faw4InterleaveExtractFiles(files)
	scheduleOpen := func() {
		for openInFlight < openWindow && nextOpen < len(order) {
			oi := nextOpen
			a := files[order[oi]]
			nextOpen++
			if a.Size > faw4ExtractParallelFileMax {
				continue
			}
			ch := make(chan faw4OpenResult, 1)
			openChs[oi] = ch
			openJobs <- faw4PreOpenJob{full: filepath.Join(sink.Stage(), filepath.FromSlash(a.Name)), ch: ch}
			openInFlight++
		}
	}
	scheduleOpen()
	jobs := make(chan faw4FastWriteJob, window)
	finishJobs := make(chan faw4FinishJob, window+writeWorkers+8)
	doneCh := make(chan error, window+writeWorkers*4+8)
	bufPool := make(chan []byte, window+writeWorkers*3+8)
	var hashJobs chan faw4HashJob
	var hwg sync.WaitGroup
	if total >= 256<<10 && writeWorkers > 1 {
		hashJobs = make(chan faw4HashJob, window+writeWorkers*3+8)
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
	var fwg sync.WaitGroup
	for w := 0; w < 2; w++ {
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
			cancelFast()
			close(jobs)
			wg.Wait()
			close(finishJobs)
			fwg.Wait()
			if hashJobs != nil {
				close(hashJobs)
				hwg.Wait()
			}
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
	inFlight := 0
	var done uint64
	var lastProgress time.Time
	blockSize := uint64(parsed.header.BlockSize)
	mark := func(name string) {
		if time.Since(lastProgress) >= 120*time.Millisecond || done == total {
			emitWorkProgress(ctx, "read", int64(done), int64(total))
			progress(int(done*99/max(uint64(1), total)), faw4Tr("Распаковка: ")+name)
			lastProgress = time.Now()
		}
	}
	drain := func() error {
		for inFlight >= window {
			e := <-doneCh
			inFlight--
			if e != nil {
				return e
			}
		}
		return nil
	}
	for oi, idx := range order {
		a := files[idx]
		if e := check(ctx); e != nil {
			return e
		}
		if e := drain(); e != nil {
			return e
		}
		full := filepath.Join(sink.Stage(), filepath.FromSlash(a.Name))
		hasTime := a.DateKnown && faw4ValidStamp(a.Modified)
		var modTime time.Time
		if hasTime {
			modTime = time.Unix(a.Modified, 0)
		}
		if a.Size <= faw4ExtractParallelFileMax {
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
			pos := 0
			cursor, left := a.Start, a.Size
			for left > 0 {
				if e := check(ctx); e != nil {
					faw4FastReturnBuf(bufPool, data)
					return e
				}
				gi := int(cursor / blockSize)
				raw, e := loadBlock(gi)
				if e != nil {
					faw4FastReturnBuf(bufPool, data)
					return e
				}
				offset := cursor % blockSize
				if offset >= uint64(len(raw)) {
					faw4FastReturnBuf(bufPool, data)
					return errors.New("Повреждён блок FAW 4")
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
				mark(a.Name)
			}
			ores := <-openChs[oi]
			openChs[oi] = nil
			openInFlight--
			if ores.err != nil {
				faw4FastReturnBuf(bufPool, data)
				return ores.err
			}
			scheduleOpen()
			jobs <- faw4FastWriteJob{
				full: full, stage: ores.st, hasStage: true, data: data, hash: a.Hash,
				hasTime: hasTime, modTime: modTime, mode: faw4FileMode(a.Mode), chmod: a.Mode != 0,
				pool: bufPool, hashPool: hashJobs,
			}
			inFlight++
			continue
		}
		w, e := sink.File(a.Name)
		if e != nil {
			return e
		}
		hash := sha256.New()
		cursor, left := a.Start, a.Size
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
			mark(a.Name)
		}
		if ce := w.Close(); e == nil {
			e = ce
		}
		if e == nil && !equalBytes(hash.Sum(nil), a.Hash[:]) {
			e = errors.New(faw4Tr("SHA-256 файла не совпадает"))
		}
		if e != nil {
			return e
		}
		if hasTime {
			_ = os.Chtimes(full, modTime, modTime)
		}
		if a.Mode != 0 {
			faw4ChmodPath(full, faw4FileMode(a.Mode))
		}
	}
	for inFlight > 0 {
		e := <-doneCh
		inFlight--
		if e != nil {
			return e
		}
	}
	closeWorkers()
	faw4ApplyModes(sink, modes)
	return sink.Publish(ctx)
}
