package iox

import (
	"bytes"
	"io"
)

// Boundary ABI seam. Everything else in iox is implemented in zero-import
// files; only aliases/sentinels that must keep exact stdlib identity live
// here (callers compare ErrEOF/ErrClosedPipe and pass io.Reader values).

type (
	Reader     = io.Reader
	Writer     = io.Writer
	Closer     = io.Closer
	ReadCloser = io.ReadCloser
	ReaderAt   = io.ReaderAt
)

var (
	EOF              = io.EOF
	ErrUnexpectedEOF = io.ErrUnexpectedEOF
	ErrNoProgress    = io.ErrNoProgress
	ErrClosedPipe    = io.ErrClosedPipe
)

// NewReader is the hot in-memory reader used by AV/archive paths; keeping the
// stdlib bytes.Reader here preserves its exact concrete ABI and speed.
func NewReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }
