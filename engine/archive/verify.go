package archive

import (
	"engine/v2/archive/internal/compat"
	"engine/v2/internal/bytex"
	"engine/v2/internal/iox"
	"io"
)

type writeTracker struct {
	w   iox.Writer
	err error
}

func (t *writeTracker) Write(p []byte) (int, error) {
	if t.err != nil {
		return 0, t.err
	}
	n, err := t.w.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	if err != nil {
		t.err = err
	}
	return n, err
}

type archiveHash interface {
	Write([]byte) (int, error)
	Sum([]byte) []byte
}

// WriteEntry writes one entry's file bytes to w. Directories are rejected.
func (a *Archive) WriteEntry(w iox.Writer, path string) error {
	if w == nil {
		return ErrInvalidOption
	}
	e, ok := a.Entry(path)
	if !ok {
		return ErrNotFound
	}
	if e.IsDir {
		return ErrUnsupported
	}
	if e.Size == 0 {
		return nil
	}
	idx, err := a.ensureEngine()
	if err != nil {
		return err
	}
	tw := &writeTracker{w: w}
	n, err := idx.Extract(tw, e.DataOffset, e.Size)
	if err != nil {
		if tw.err != nil {
			return tw.err
		}
		return wrapCorrupt(err)
	}
	if n != e.Size {
		return ErrCorrupt
	}
	return nil
}

type verifyFile struct {
	size, done uint64
	want       [32]byte
	h          archiveHash
}

// Verify checks the FAWENG container blocks, whole-stream SHA-256 and every
// entry's size/SHA-256 without writing files.
func (a *Archive) Verify() error {
	if a.payloadLength == 0 {
		if a.totalData != 0 {
			return ErrCorrupt
		}
		for i := range a.entries {
			e := &a.entries[i]
			if e.Size != 0 {
				return ErrCorrupt
			}
			if !e.IsDir && e.SHA256 != (compat.SHA256Sum(nil)) {
				return ErrCorrupt
			}
		}
		return nil
	}
	idx, err := a.ensureEngine()
	if err != nil {
		return err
	}
	var files []verifyFile
	for i := range a.entries {
		e := &a.entries[i]
		if e.IsDir {
			continue
		}
		if e.Size == 0 {
			if e.SHA256 != compat.SHA256Sum(nil) {
				return ErrCorrupt
			}
			continue
		}
		files = append(files, verifyFile{size: e.Size, want: e.SHA256, h: compat.NewSHA256()})
	}
	whole := compat.NewSHA256()
	var pos, vi, fiDone uint64
	for bi := 0; bi < idx.BlockCount(); bi++ {
		data, err := idx.ReadBlock(bi)
		if err != nil {
			return wrapCorrupt(err)
		}
		_, _ = whole.Write(data)
		off := 0
		for off < len(data) {
			if vi >= uint64(len(files)) {
				return ErrCorrupt
			}
			f := &files[vi]
			remain := f.size - f.done
			take := uint64(len(data) - off)
			if take > remain {
				take = remain
			}
			_, _ = f.h.Write(data[off : off+int(take)])
			f.done += take
			off += int(take)
			pos += take
			if f.done == f.size {
				if !bytex.Equal(f.h.Sum(nil), f.want[:]) {
					return ErrCorrupt
				}
				vi++
			}
		}
		fiDone = pos
	}
	_ = fiDone
	if vi != uint64(len(files)) || pos != a.totalData {
		return ErrCorrupt
	}
	if want := idx.SHA256(); !bytex.Equal(whole.Sum(nil), want[:]) {
		return ErrCorrupt
	}
	return nil
}
