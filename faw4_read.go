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
		dec, e := engine.NewZstdDecoder(engine.ZstdDecodeOptions{MaxWindow: 8 << 20, MaxMemory: faw4CatalogueLimit, LowMem: true})
		if e != nil {
			return nil, errors.New("Повреждён каталог FAW 4")
		}
		out, e := dec.DecodeAll(payload, make([]byte, 0, min(len(payload)*2, 4<<20)))
		dec.Close()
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
		dec, e := engine.NewZstdDecoder(engine.ZstdDecodeOptions{MaxWindow: uint64(parsed.header.BlockSize), MaxMemory: b.Raw, LowMem: true})
		if e != nil {
			return nil, corrupt
		}
		out, e := dec.DecodeAll(payload, make([]byte, 0, int(b.Raw)))
		dec.Close()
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

func faw4ChmodOne(sink *extractionSink, m faw4ModeApply) {
	if sink.selected != "" && sink.selected != m.name {
		return
	}
	if !sink.filter.matches(m.name, false) {
		return
	}
	full := filepath.Join(sink.stage, filepath.FromSlash(m.name))
	_ = os.Chmod(full, m.mode&^(os.ModeSetuid|os.ModeSetgid))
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
	if parallel > 4 {
		parallel = 4
	}
	if parallel < 1 {
		parallel = 1
	}
	p.ahead = parallel - 1
	return p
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
	if p.curRaw != nil {
		clear(p.curRaw)
		p.curRaw = nil
	}
	p.curIdx = -1
}

func (p *faw4BlockPrefetcher) setCurrent(gi int, raw []byte) {
	if p.curRaw != nil && p.curIdx != gi {
		clear(p.curRaw)
	}
	p.curIdx = gi
	p.curRaw = raw
}

func (p *faw4BlockPrefetcher) schedule(from int) {
	if p.closed || p.ahead <= 0 {
		return
	}
	limit := from + p.ahead
	if limit >= len(p.parsed.cat.Blocks) {
		limit = len(p.parsed.cat.Blocks) - 1
	}
	for j := from + 1; j <= limit; j++ {
		if j == p.curIdx {
			continue
		}
		if _, ok := p.inflight[j]; ok {
			continue
		}
		fut := &faw4BlockFuture{done: make(chan faw4BlockValue, 1)}
		p.inflight[j] = fut
		p.wg.Add(1)
		go func(idx int, f *faw4BlockFuture) {
			defer p.wg.Done()
			if p.ctx != nil {
				if e := p.ctx.Err(); e != nil {
					f.done <- faw4BlockValue{err: e}
					return
				}
			}
			raw, err := decodeFAW4Block(p.parsed, p.src, idx)
			f.done <- faw4BlockValue{raw: raw, err: err}
		}(j, fut)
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
	} else {
		var e error
		raw, e = decodeFAW4Block(p.parsed, p.src, gi)
		if e != nil {
			return nil, e
		}
	}
	p.setCurrent(gi, raw)
	p.schedule(gi)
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
			if fixed, re := faw4RepairArchive(ctx, p); re == nil && fixed > 0 && ctx.Err() == nil {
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
		fixed, re := faw4RepairArchive(ctx, p)
		if re != nil || fixed == 0 || ctx.Err() != nil {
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
