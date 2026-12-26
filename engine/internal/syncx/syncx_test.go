package syncx

import (
	"sync"
	"testing"
)

func TestMutexMutualExclusion(t *testing.T) {
	m := NewMutex()
	counter := 0
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				m.Lock()
				counter++
				m.Unlock()
			}
		}()
	}
	wg.Wait()
	if counter != 16*500 {
		t.Fatalf("counter = %d", counter)
	}
	if !m.TryLock() {
		t.Fatalf("TryLock failed on free mutex")
	}
	if m.TryLock() {
		t.Fatalf("TryLock succeeded on locked mutex")
	}
	m.Unlock()
}

func TestPoolBounds(t *testing.T) {
	p := NewPoolN(func() any { return make([]byte, 64) }, 2)
	p.Put([]byte{1})
	p.Put([]byte{2})
	p.Put([]byte{3})
	if len(p.ch) != 2 {
		t.Fatalf("pool len = %d, want 2", len(p.ch))
	}
	if got := p.Get(); len(got.([]byte)) != 1 || got.([]byte)[0] != 1 {
		t.Fatalf("unexpected pooled value %v", got)
	}
	if got := p.Get(); len(got.([]byte)) != 1 || got.([]byte)[0] != 2 {
		t.Fatalf("unexpected pooled value %v", got)
	}
	if got := p.Get(); len(got.([]byte)) != 64 {
		t.Fatalf("pool should allocate via New, got %v", got)
	}
	var np *Pool
	if np.Get() != nil {
		t.Fatalf("nil pool Get should return nil")
	}
	np.Put([]byte{1})
}
