package rar

import (
	"bytes"
	"testing"
)

// scriptDec is a fake decompressor that writes a fixed byte script and can
// inject callbacks (for queueing filters) at chosen output positions.
type scriptDec struct {
	data   []byte
	pos    int
	hookAt map[int]func(w *decodeWnd) error
	fired  map[int]bool
}

func (s *scriptDec) version() int            { return 99 }
func (s *scriptDec) init(p *decParams) error { return nil }

func (s *scriptDec) fill(w *decodeWnd) error {
	if fn, ok := s.hookAt[s.pos]; ok && !s.fired[s.pos] {
		s.fired[s.pos] = true
		if err := fn(w); err != nil {
			return err
		}
	}
	if s.pos >= len(s.data) {
		return errEndFile
	}
	// Write a single byte per call so the window reader has to call fill
	// repeatedly and hooks fire exactly at their positions with r == w.
	limit := s.pos + 1
	if limit > len(s.data) {
		limit = len(s.data)
	}
	for s.pos < limit && w.notFull() {
		w.writeByte(s.data[s.pos])
		s.pos++
	}
	return nil
}

func runScript(t *testing.T, size int, data []byte, hooks map[int]func(w *decodeWnd) error) ([]byte, error) {
	t.Helper()
	sd := &scriptDec{data: data, hookAt: hooks, fired: map[int]bool{}}
	w := &decodeWnd{}
	w.win = make([]byte, size)
	w.size = size
	w.r, w.w = 0, 0
	w.dec = sd
	var out []byte
	buf := make([]byte, 5) // small reads exercise reslicing of d.out
	for {
		n, err := w.Read(buf)
		out = append(out, buf[:n]...)
		if err != nil {
			if err == errEndFile {
				return out, nil
			}
			return out, err
		}
	}
}

func deltaN(n int, b []byte) []byte {
	out, err := filterDelta(n, b)
	if err != nil {
		panic(err)
	}
	return out
}

func TestWindowFilterAtCurrentPosition(t *testing.T) {
	// The filter starts exactly at the read position after 40 bytes and spans
	// bytes 40..49, which are only produced by later fill calls.
	data := make([]byte, 60)
	for i := range data {
		data[i] = byte(i)
	}
	hooks := map[int]func(w *decodeWnd) error{
		40: func(w *decodeWnd) error {
			return w.queueFilter(func(b []byte, _ int64) ([]byte, error) {
				return filterDelta(1, b)
			}, 0, 10)
		},
	}
	got, err := runScript(t, 64, data, hooks)
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte(nil), data[:40]...)
	want = append(want, deltaN(1, append([]byte(nil), data[40:50]...))...)
	want = append(want, data[50:]...)
	if !bytes.Equal(got, want) {
		t.Errorf("output mismatch:\n got %v\nwant %v", got, want)
	}
}

func TestWindowFilterWithOffset(t *testing.T) {
	// A non-zero offset delays the filter start by that many bytes after the
	// position at which the descriptor was queued.
	data := make([]byte, 80)
	for i := range data {
		data[i] = byte(255 - i)
	}
	hooks := map[int]func(w *decodeWnd) error{
		40: func(w *decodeWnd) error {
			return w.queueFilter(func(b []byte, _ int64) ([]byte, error) {
				return filterDelta(2, b)
			}, 20, 10)
		},
	}
	got, err := runScript(t, 64, data, hooks)
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte(nil), data[:60]...)
	want = append(want, deltaN(2, append([]byte(nil), data[60:70]...))...)
	want = append(want, data[70:]...)
	if !bytes.Equal(got, want) {
		t.Errorf("output mismatch:\n got %v\nwant %v", got, want)
	}
}

func TestWindowFilterWrap(t *testing.T) {
	// Window of minimum size; the stream is longer than the window so the
	// filter and its data cross the circular wrap-around boundary.
	const size = minWindowSize
	data := make([]byte, size+1000)
	for i := range data {
		data[i] = byte(i*7 + i/251)
	}
	hookPos := size - 8
	hooks := map[int]func(w *decodeWnd) error{
		hookPos: func(w *decodeWnd) error {
			return w.queueFilter(func(b []byte, _ int64) ([]byte, error) {
				return filterDelta(3, b)
			}, 0, 24)
		},
	}
	got, err := runScript(t, size, data, hooks)
	if err != nil {
		t.Fatal(err)
	}
	want := append([]byte(nil), data[:hookPos]...)
	want = append(want, deltaN(3, append([]byte(nil), data[hookPos:hookPos+24]...))...)
	want = append(want, data[hookPos+24:]...)
	if !bytes.Equal(got, want) {
		t.Fatalf("output mismatch: got %d bytes, want %d bytes", len(got), len(want))
	}
}

func TestWindowInvalidFilterOffset(t *testing.T) {
	w := &decodeWnd{win: make([]byte, 64), size: 64}
	if err := w.queueFilter(nil, 10, 4); err != nil {
		t.Fatalf("first queueFilter: %v", err)
	}
	if err := w.queueFilter(nil, 5, 4); err != ErrInvalidFilter {
		t.Errorf("second queueFilter = %v, want ErrInvalidFilter", err)
	}
	// Exhausting the filter queue must fail cleanly rather than grow forever.
	w2 := &decodeWnd{win: make([]byte, 64), size: 64}
	for i := 0; i < maxQueuedFilters; i++ {
		if err := w2.queueFilter(nil, 1<<20, 1); err != nil {
			t.Fatalf("queueFilter %d: %v", i, err)
		}
	}
	if err := w2.queueFilter(nil, 1<<20, 1); err != ErrTooManyFilters {
		t.Errorf("overflow queueFilter = %v, want ErrTooManyFilters", err)
	}
}
