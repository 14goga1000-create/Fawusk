package faw5

import (
	"engine/v2/internal/errfmt"
	"io/fs"
	"os"
)

type updEntry struct {
	rec  manifestRec
	refs []int
}

type updInter struct {
	old    int
	off    int64
	encLen int
	meta   chunkMeta
}

type updBuilder struct {
	a        *Archive
	out      *cryptoContext
	cutter   chunkCutter
	codec    Codec
	level    Level
	spool    *os.File
	spoolN   int64
	inters   []updInter
	dedup    map[[32]byte]int
	entries  map[string]*updEntry
	chunkBuf []byte
}

func (b *updBuilder) addChunk(raw []byte) (int, error) {
	h := b.out.hashChunk(raw)
	if id, ok := b.dedup[h]; ok {
		return id, nil
	}
	if len(b.inters) >= maxCount-1 {
		return 0, errfmt.Errorf("faw5: too many chunks")
	}
	enc, ccodec, err := encodeChunk(raw, b.codec, b.level)
	if err != nil {
		return 0, err
	}
	if len(enc) == 0 || len(enc) > maxChunkMax+2048 {
		return 0, errfmt.Errorf("faw5: encoded chunk size out of range")
	}
	stored := len(enc)
	if b.out.encrypted {
		stored += 16
	}
	if stored < 1 {
		return 0, errfmt.Errorf("faw5: empty chunk")
	}
	off := b.spoolN
	if err := writeAll(b.spool, enc); err != nil {
		return 0, err
	}
	b.spoolN += int64(len(enc))
	id := len(b.inters)
	b.inters = append(b.inters, updInter{old: -1, off: off, encLen: len(enc), meta: chunkMeta{
		hash: h, rawLen: uint32(len(raw)), storedLen: uint32(stored), codec: ccodec,
	}})
	b.dedup[h] = id
	return id, nil
}

func (b *updBuilder) stageFile(src string) ([]int, uint64, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return nil, 0, err
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, 0, errfmt.Errorf("faw5: not a regular file: %s", src)
	}
	f, err := os.Open(src)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	refs := make([]int, 0, 4)
	var total uint64
	if len(b.chunkBuf) < b.cutter.max {
		b.chunkBuf = make([]byte, b.cutter.max)
	}
	err = forEachChunkBuf(f, b.cutter, b.chunkBuf, func(chunk []byte) error {
		id, aerr := b.addChunk(chunk)
		if aerr != nil {
			return aerr
		}
		refs = append(refs, id)
		total += uint64(len(chunk))
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	if total != uint64(info.Size()) {
		return nil, 0, errfmt.Errorf("faw5: source changed while reading: %s", src)
	}
	return refs, total, nil
}

func initBuilder(a *Archive) *updBuilder {
	b := &updBuilder{a: a, dedup: make(map[[32]byte]int, len(a.chunks)), entries: make(map[string]*updEntry, len(a.recs))}
	b.inters = make([]updInter, len(a.chunks))
	for i, cm := range a.chunks {
		b.inters[i] = updInter{old: i, meta: cm}
		b.dedup[cm.hash] = i
	}
	for _, rec := range a.recs {
		e := &updEntry{rec: rec}
		if !rec.isDir {
			e.refs = make([]int, rec.chunkCount)
			for j := uint32(0); j < rec.chunkCount; j++ {
				e.refs[j] = int(a.refs[int(rec.firstChunk)+int(j)])
			}
		}
		b.entries[rec.name] = e
	}
	return b
}

func (b *updBuilder) close() {
	if b.spool != nil {
		b.spool.Close()
		os.Remove(b.spool.Name())
		b.spool = nil
	}
}
