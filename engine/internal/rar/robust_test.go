package rar

import (
	"bytes"
	"math/rand"
	"testing"
)

func rarRobustOpen(t *testing.T, data []byte) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("rar panic on %d bytes: %v", len(data), r)
		}
	}()
	r, err := NewReader(bytes.NewReader(data), Options{})
	if err == nil && r != nil {
		_ = r
	}
}

func TestNewReaderMutatedNoPanic(t *testing.T) {
	sigs := [][]byte{
		[]byte("Rar!\x1a\x07\x00"),
		[]byte("Rar!\x1a\x07\x01\x00"),
		[]byte("Rar!\x1a\x07\x01\x00\x00"),
		nil,
	}
	for _, d := range sigs {
		rarRobustOpen(t, d)
	}
	rng := rand.New(rand.NewSource(20261226))
	for i := 0; i < 96; i++ {
		b := make([]byte, 4+rng.Intn(512))
		rng.Read(b)
		if i%3 == 0 {
			copy(b, sigs[i%2])
		}
		rarRobustOpen(t, b)
	}
}
