package archive

import (
	"engine/v2/internal/fmtx"
	"engine/v2/internal/iox"
	"engine/v2/internal/syncx"

	faweng "engine/v2/internal/faweng"
)

// Archive is a validated, read-only FAWARC01 archive backed by a ReaderAt.
type Archive struct {
	ra            iox.ReaderAt
	closer        iox.Closer
	entries       []Entry
	byPath        map[string]int
	payloadLength uint64
	totalData     uint64
	mu            *syncx.Mutex
	eng           *faweng.Indexed
	engErr        error
}

func wrapCorrupt(err error) error {
	if err == nil {
		return nil
	}
	return fmtx.Errorf("%w: %v", ErrCorrupt, err)
}

// Close closes the underlying file when the archive was opened with Open.
func (a *Archive) Close() error {
	if a == nil || a.closer == nil {
		return nil
	}
	err := a.closer.Close()
	a.closer = nil
	return err
}

// Entries returns a copy of the archive entry index in canonical path order.
func (a *Archive) Entries() []Entry {
	out := make([]Entry, len(a.entries))
	copy(out, a.entries)
	return out
}

// Entry looks up one entry by exact archive path.
func (a *Archive) Entry(path string) (Entry, bool) {
	i, ok := a.byPath[path]
	if !ok {
		return Entry{}, false
	}
	return a.entries[i], true
}
