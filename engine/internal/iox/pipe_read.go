package iox

func (p *PipeReader) Read(out []byte) (int, error) {
	p.rmu.Lock()
	defer p.rmu.Unlock()
	for {
		p.mu.Lock()
		if p.pending != nil {
			if len(out) == 0 {
				p.mu.Unlock()
				return 0, nil
			}
			req := p.pending
			n := copy(out, req.b[p.pendOff:])
			p.pendOff += n
			if p.pendOff >= len(req.b) {
				p.pending = nil
				req.n = len(req.b)
				req.err = nil
				close(req.done)
			}
			p.mu.Unlock()
			return n, nil
		}
		if p.readClosed {
			err := p.rerr
			p.mu.Unlock()
			return 0, err
		}
		if p.writerClosed {
			err := p.werr
			p.mu.Unlock()
			return 0, err
		}
		if p.wait == nil {
			p.wait = make(chan *pipeReq, 1)
		}
		ch := p.wait
		closed := p.closed
		wclosed := p.wclosed
		p.mu.Unlock()
		select {
		case req := <-ch:
			p.mu.Lock()
			if p.wait == ch {
				p.wait = nil
			}
			if p.readClosed {
				req.n = 0
				req.err = ErrClosedPipe
				close(req.done)
				err := p.rerr
				p.mu.Unlock()
				return 0, err
			}
			p.pending = req
			p.pendOff = 0
			p.mu.Unlock()
		case <-closed:
		case <-wclosed:
		}
	}
}

func (p *PipeReader) Close() error {
	p.mu.Lock()
	if p.readClosed {
		p.mu.Unlock()
		return nil
	}
	p.readClosed = true
	p.rerr = ErrClosedPipe
	if p.pending != nil {
		req := p.pending
		p.pending = nil
		req.n = 0
		req.err = ErrClosedPipe
		close(req.done)
	}
	close(p.closed)
	p.mu.Unlock()
	return nil
}
