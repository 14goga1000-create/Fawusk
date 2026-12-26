package zip

import (
	"bytes"
	"math/rand"
	"testing"
	"time"
)

func zipRobustOpen(t *testing.T, data []byte) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("zip panic on %d bytes: %v", len(data), r)
		}
	}()
	_, _ = NewReader(bytes.NewReader(data), int64(len(data)))
}

func TestNewReaderMutatedNoPanic(t *testing.T) {
	var valid bytes.Buffer
	w := NewWriter(&valid)
	if err := w.Add("f.txt", []byte("hello zip robust test payload"), 0, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	src := valid.Bytes()
	for _, d := range [][]byte{src, src[:len(src)/2], src[:10], nil, []byte{0x50, 0x4b, 0x05, 0x06}} {
		zipRobustOpen(t, d)
	}
	rng := rand.New(rand.NewSource(20261226))
	for i := 0; i < 64; i++ {
		mut := append([]byte(nil), src...)
		if i%2 == 0 {
			mut[rng.Intn(len(mut))] ^= byte(1 + rng.Intn(255))
		} else {
			mut = mut[:rng.Intn(len(mut))]
		}
		zipRobustOpen(t, mut)
	}
	for i := 0; i < 64; i++ {
		b := make([]byte, rng.Intn(512))
		rng.Read(b)
		zipRobustOpen(t, b)
	}
}
