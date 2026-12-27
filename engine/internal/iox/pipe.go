package iox

import "engine/v2/internal/syncx"

// Zero-stdlib in-memory pipe with io.Pipe semantics for engine consumers:
// Write blocks until all bytes are consumed by Read or the reader is closed.

type pipeReq struct {
	b    []byte
	n    int
	err  error
	done chan struct{}
}

type PipeReader struct {
	rmu          *syncx.Mutex
	mu           *syncx.Mutex
	wait         chan *pipeReq
	pending      *pipeReq
	pendOff      int
	closed       chan struct{}
	wclosed      chan struct{}
	readClosed   bool
	writerClosed bool
	rerr         error
	werr         error
}

type PipeWriter struct {
	r   *PipeReader
	wmu *syncx.Mutex
}

func Pipe() (*PipeReader, *PipeWriter) {
	r := &PipeReader{
		rmu:     syncx.NewMutex(),
		mu:      syncx.NewMutex(),
		closed:  make(chan struct{}),
		wclosed: make(chan struct{}),
	}
	w := &PipeWriter{r: r, wmu: syncx.NewMutex()}
	return r, w
}
