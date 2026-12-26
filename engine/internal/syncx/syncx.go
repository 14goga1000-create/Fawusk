package syncx

// Mutex is a channel-based mutual exclusion lock with no stdlib imports.
// It must be created with NewMutex.
type Mutex struct {
	ch chan struct{}
}

func NewMutex() *Mutex {
	return &Mutex{ch: make(chan struct{}, 1)}
}

func (m *Mutex) Lock() {
	if m == nil || m.ch == nil {
		panic("syncx: Lock on uninitialized Mutex")
	}
	m.ch <- struct{}{}
}

func (m *Mutex) Unlock() {
	if m == nil || m.ch == nil {
		panic("syncx: Unlock on uninitialized Mutex")
	}
	select {
	case <-m.ch:
		return
	default:
		panic("syncx: Unlock of unlocked Mutex")
	}
}

func (m *Mutex) TryLock() bool {
	if m == nil || m.ch == nil {
		return false
	}
	select {
	case m.ch <- struct{}{}:
		return true
	default:
		return false
	}
}

// Pool is a bounded channel-based object pool. Retained objects are capped at
// perPool entries (default 8 unless NewPoolN is used) so long-lived processes
// cannot grow without bound.
type Pool struct {
	ch  chan any
	New func() any
}

func NewPool(newFunc func() any) *Pool {
	return NewPoolN(newFunc, 8)
}

func NewPoolN(newFunc func() any, capacity int) *Pool {
	if capacity < 0 {
		capacity = 0
	}
	return &Pool{ch: make(chan any, capacity), New: newFunc}
}

func (p *Pool) Get() any {
	if p == nil {
		return nil
	}
	select {
	case v := <-p.ch:
		if v != nil {
			return v
		}
	default:
	}
	if p.New != nil {
		return p.New()
	}
	return nil
}

func (p *Pool) Put(v any) {
	if p == nil || v == nil {
		return
	}
	select {
	case p.ch <- v:
	default:
	}
}
