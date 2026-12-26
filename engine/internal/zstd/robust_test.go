package zstd

import (
	"bytes"
	"math/rand"
	"testing"
)

func zstdRobustCall(t *testing.T, src []byte) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic on input len=%d: %v", len(src), r)
		}
	}()
	_, _ = DecodeAll(src, nil, DecodeOptions{})
}

func TestDecodeAllMutatedNoPanic(t *testing.T) {
	var buf bytes.Buffer
	w, err := NewWriter(&buf, EncodeOptions{Level: SpeedFastest})
	if err != nil {
		t.Fatal(err)
	}
	text := bytes.Repeat([]byte("the quick brown fox jumps over the lazy dog 0123456789\n"), 512)
	if _, err := w.Write(text); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	valid := buf.Bytes()
	rng := rand.New(rand.NewSource(101))
	for i := 0; i < 64; i++ {
		mut := append([]byte(nil), valid...)
		if i%2 == 0 && len(mut) > 0 {
			mut[rng.Intn(len(mut))] ^= byte(1 + rng.Intn(255))
		} else if len(mut) > 1 {
			mut = mut[:rng.Intn(len(mut))]
		}
		zstdRobustCall(t, mut)
	}
	for i := 0; i < 64; i++ {
		n := rng.Intn(512)
		b := make([]byte, n)
		rng.Read(b)
		zstdRobustCall(t, b)
	}
}
