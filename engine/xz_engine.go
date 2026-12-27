package engine

// Own XZ/LZMA2 engine facade; implementation is private in lawo/internal/xz
// and lawo/internal/lzma.

import (
	"io"

	laxz "engine/v2/internal/xz"
)

// XZOptions bounds XZ decoder memory.
type XZOptions struct {
	MaxMemory uint64
}

// NewXZReader creates a streaming XZ decoder for r using default limits.
func NewXZReader(r io.Reader) (io.Reader, error) {
	return laxz.NewReader(r)
}

// NewXZReaderOptions creates a streaming XZ decoder with explicit limits.
func NewXZReaderOptions(r io.Reader, opts XZOptions) (io.Reader, error) {
	if fn := laxz.NewReaderOptions; fn != nil {
		return fn(r, laxz.Options{MaxMemory: opts.MaxMemory})
	}
	return laxz.NewReader(r)
}

// NewXZWriter creates the own XZ writer (used for tests and utility streams).
func NewXZWriter(w io.Writer) (io.WriteCloser, error) {
	return laxz.NewWriter(w)
}
