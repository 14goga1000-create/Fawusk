package iox

func (p *PipeWriter) Write(b []byte) (int, error) {
	p.wmu.Lock()
	defer p.wmu.Unlock()
	p.r.mu.Lock()
	if p.r.readClosed {
		p.r.mu.Unlock()
		return 0, ErrClosedPipe
	}
	if p.r.writerClosed {
		p.r.mu.Unlock()
		return 0, ErrClosedPipe
	}
	if len(b) == 0 {
		p.r.mu.Unlock()
		return 0, nil
	}
	if p.r.wait == nil {
		p.r.wait = make(chan *pipeReq, 1)
	}
	ch := p.r.wait
	closed := p.r.closed
	p.r.mu.Unlock()
	req := &pipeReq{b: b, done: make(chan struct{})}
	select {
	case ch <- req:
	case <-closed:
		return 0, ErrClosedPipe
	}
	select {
	case <-req.done:
		return req.n, req.err
	case <-closed:
		return 0, ErrClosedPipe
	}
}

func (p *PipeWriter) Close() error { return p.CloseWithError(nil) }

func (p *PipeWriter) CloseWithError(err error) error {
	p.r.mu.Lock()
	if p.r.writerClosed {
		p.r.mu.Unlock()
		return ErrClosedPipe
	}
	if err == nil {
		err = EOF
	}
	p.r.writerClosed = true
	p.r.werr = err
	close(p.r.wclosed)
	p.r.mu.Unlock()
	return nil
}
