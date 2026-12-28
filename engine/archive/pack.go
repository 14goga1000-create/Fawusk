package archive

import (
	"engine/v2/archive/internal/compat"
	"engine/v2/internal/errcore"
	faweng "engine/v2/internal/faweng"
	"engine/v2/internal/iox"
	"engine/v2/internal/sortx"
	"engine/v2/internal/sys"
	"io"
)

func writeExact(w iox.Writer, p []byte) error {
	n, err := w.Write(p)
	if err != nil {
		return err
	}
	if n != len(p) {
		return io.ErrShortWrite
	}
	return nil
}

type countWriter struct {
	w iox.Writer
	n uint64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += uint64(n)
	return n, err
}

// Pack writes roots (files and/or directories) into a single FAWARC01 archive
// on w. Entry paths are the base names of roots and descendants, sorted
// bytewise, and the archive bytes are deterministic for identical inputs and
// options. Symlinks and special files are rejected, never followed.
func Pack(w iox.Writer, roots []string, opts Options) (err error) {
	if w == nil || len(roots) == 0 {
		return ErrInvalidOption
	}
	opts, err = opts.normalized()
	if err != nil {
		return err
	}
	if opts.Engine.BlockSize == 0 {
		opts.Engine.BlockSize = faweng.DefaultBlockSize
	}
	if opts.Engine.BlockSize < 1 || opts.Engine.BlockSize > faweng.MaxBlockSize ||
		opts.Engine.Level < faweng.LevelFast || opts.Engine.Level > faweng.LevelBest ||
		opts.Engine.Workers < 0 {
		return ErrInvalidOption
	}
	items, err := collectPackItems(roots, opts)
	if err != nil {
		return err
	}
	sortx.Slice(items, func(i, j int) bool { return items[i].entry.Path < items[j].entry.Path })
	if len(items) == 0 || len(items) > opts.MaxEntries {
		return ErrLimit
	}
	if _, err := encodeIndex(make([]Entry, 0, len(items))); err != nil {
		return err
	}
	entries := make([]Entry, len(items))
	var total uint64
	for i := range items {
		e := items[i].entry
		if err := validatePath(e.Path, opts.MaxPathLen); err != nil {
			return err
		}
		if i > 0 && e.Path <= entries[i-1].Path {
			if e.Path == entries[i-1].Path {
				return ErrUnsafePath
			}
		}
		e.DataOffset = total
		if !e.IsDir {
			if e.Size > opts.MaxFileSize || e.Size > opts.MaxTotalSize || e.Size > opts.MaxTotalSize-total {
				return ErrLimit
			}
			if total > ^uint64(0)-e.Size {
				return ErrLimit
			}
			total += e.Size
			if total > opts.MaxTotalSize {
				return ErrLimit
			}
		}
		entries[i] = e
	}
	// Reject duplicate paths after sorting.
	for i := 1; i < len(entries); i++ {
		if entries[i].Path == entries[i-1].Path || entries[i].Path < entries[i-1].Path {
			return ErrUnsafePath
		}
	}
	hdr := encodeHeader(uint32(opts.Engine.BlockSize), opts.Engine.Level)
	if err := writeExact(w, hdr[:]); err != nil {
		return err
	}
	cw := &countWriter{w: w}
	ew, err := faweng.NewWriter(cw, opts.Engine)
	if err != nil {
		return err
	}
	closed := false
	defer func() {
		if err != nil && !closed {
			ew.Abort()
		}
	}()
	buf := make([]byte, 64<<10)
	for i := range items {
		e := &entries[i]
		if e.IsDir {
			continue
		}
		if err := packFile(ew, items[i].src, e, buf); err != nil {
			return err
		}
	}
	if err := ew.Close(); err != nil {
		return err
	}
	closed = true
	indexData, err := encodeIndex(entries)
	if err != nil {
		return err
	}
	indexOffset := uint64(HeaderSize) + cw.n
	if err = writeExact(w, indexData); err != nil {
		return err
	}
	ft := encodeFooter(footer{
		indexOffset:   indexOffset,
		indexLength:   uint64(len(indexData)),
		payloadLength: cw.n,
		totalData:     total,
		entryCount:    uint32(len(entries)),
		indexCRC:      indexCRC(indexData),
	})
	if err = writeExact(w, ft[:]); err != nil {
		return err
	}
	return nil
}

func packFile(ew *faweng.Writer, src string, e *Entry, buf []byte) error {
	f, err := sys.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	h := compat.NewSHA256()
	var copied uint64
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			if _, werr := ew.Write(buf[:n]); werr != nil {
				return werr
			}
			_, _ = h.Write(buf[:n])
			copied += uint64(n)
			if copied > e.Size {
				return errcore.New("fawarc: source changed during pack")
			}
		}
		if rerr == iox.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if copied != e.Size {
		return errcore.New("fawarc: source size changed during pack")
	}
	copy(e.SHA256[:], h.Sum(nil))
	return nil
}
