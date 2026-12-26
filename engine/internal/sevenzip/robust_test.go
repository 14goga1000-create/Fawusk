package sevenzip

import (
	"bytes"
	"math/rand"
	"testing"
)

func szRobustOpen(t *testing.T, data []byte) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("7z panic on %d bytes: %v", len(data), r)
		}
	}()
	_, _ = NewReader(bytes.NewReader(data), int64(len(data)))
}

func TestNewReaderMutatedNoPanic(t *testing.T) {
	sig := []byte{'7', 'z', 0xbc, 0xaf, 0x27, 0x1c}
	for i := 0; i < 4; i++ {
		szRobustOpen(t, sig[:i])
	}
	szRobustOpen(t, nil)
	rng := rand.New(rand.NewSource(20261226))
	for i := 0; i < 96; i++ {
		n := rng.Intn(512)
		b := make([]byte, n)
		rng.Read(b)
		if n >= len(sig) && i%3 == 0 {
			copy(b, sig)
		}
		szRobustOpen(t, b)
	}
	for i := 0; i < 32; i++ {
		b := make([]byte, len(sig)+i)
		copy(b, sig)
		rng.Read(b[len(sig):])
		szRobustOpen(t, b)
	}
}
