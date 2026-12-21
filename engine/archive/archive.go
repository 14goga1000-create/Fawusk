package archive

import (
	"fmt"
	"io"
	"sync"

	"engine"
)

// Archive is a validated, read-only FAWARC01 archive backed by a ReaderAt.
type Archive struct {
	ra            io.ReaderAt
	closer        io.Closer
	entries       []Entry
	byPath        map[string]int
	payloadLength uint64
	totalData     uint64
	mu            sync.Mutex
	eng           *engine.Indexed
	engErr        error
}

func wrapCorrupt(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %v", ErrCorrupt, err)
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
