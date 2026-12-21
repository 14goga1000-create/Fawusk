package engine

import (
	"bytes"
	"testing"
)

func detBytes(n int, seed uint64) []byte {
	b := make([]byte, n)
	x := seed | 1
	for i := range b {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		b[i] = byte(x >> 24)
	}
	return b
}

func codecSamples() map[string][]byte {
	text := bytes.Repeat([]byte("Fawusk Engine 0.1 codec test line with repeated words and numbers 0123456789.\n"), 3000)
	mixed := append([]byte{}, text[:90000]...)
	mixed = append(mixed, detBytes(70000, 12345)...)
	mixed = append(mixed, make([]byte, 40000)...)
	mixed = append(mixed, []byte("abcabcabcabcabcabcabcabcabcabcabcabcabcabc")...)
	rep := bytes.Repeat([]byte("A"), 50000)
	return map[string][]byte{
		"empty":  {},
		"one":    []byte("x"),
		"short":  []byte("hello hello hello"),
		"zeros":  make([]byte, 200000),
		"repeat": rep,
		"text":   text,
		"random": detBytes(200000, 999),
		"mixed":  mixed,
		"allbyte": func() []byte {
			b := make([]byte, 4096)
			for i := range b {
				b[i] = byte(i)
			}
			return b
		}(),
	}
}

func TestCodecRoundTripAllLevels(t *testing.T) {
	for name, src := range codecSamples() {
		for _, lv := range []Level{LevelFast, LevelBalanced, LevelBest} {
			enc := EncodeBlock(src, lv)
			enc2 := EncodeBlock(src, lv)
			if !bytes.Equal(enc, enc2) {
				t.Fatalf("%s/%s: non-deterministic encode", name, lv)
			}
			dec, err := DecodeBlock(len(src), enc)
			if err != nil {
				t.Fatalf("%s/%s: decode: %v (enc=%d raw=%d)", name, lv, err, len(enc), len(src))
			}
			if !bytes.Equal(dec, src) {
				t.Fatalf("%s/%s: decoded mismatch", name, lv)
			}
		}
	}
}

func TestCodecLargeLimits(t *testing.T) {
	// Explicitly exercise match lengths around min/max and large distances.
	base := bytes.Repeat([]byte("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"), 7000)
	var src []byte
	src = append(src, base...)
	src = append(src, base[:273]...)
	src = append(src, bytes.Repeat([]byte{0}, 1000)...)
	src = append(src, base[:5000]...)
	src = append(src, []byte{1, 2, 3, 4, 1, 2, 3, 4, 1, 2, 3, 4}...)
	enc := EncodeBlock(src, LevelBest)
	dec, err := DecodeBlock(len(src), enc)
	if err != nil || !bytes.Equal(dec, src) {
		t.Fatalf("large limits roundtrip failed: err=%v len=%d/%d", err, len(dec), len(src))
	}
}

func TestDecodeBlockCorruptionNoPanic(t *testing.T) {
	src := codecSamples()["text"]
	enc := EncodeBlock(src, LevelBalanced)
	for cut := 0; cut < len(enc); cut += 1 + len(enc)/50 {
		out, err := DecodeBlock(len(src), enc[:cut])
		if err == nil && len(out) != len(src) {
			t.Fatalf("truncated %d: nil error with wrong length %d", cut, len(out))
		}
	}
	for i := 0; i < 80 && i < len(enc); i++ {
		mut := append([]byte{}, enc...)
		mut[i] ^= 0x5a
		out, err := DecodeBlock(len(src), mut)
		if err == nil && len(out) != len(src) {
			t.Fatalf("flip %d: nil error with wrong length", i)
		}
	}
	for _, n := range []int{0, 1, 2, 3, 7, 16, 64, 512} {
		data := detBytes(n, uint64(700+n))
		for _, dstLen := range []int{0, 1, 17, 1024} {
			out, err := DecodeBlock(dstLen, data)
			if err == nil && len(out) != dstLen {
				t.Fatalf("random data n=%d dst=%d wrong len", n, dstLen)
			}
		}
	}
	if _, err := DecodeBlock(MaxBlockSize+1, enc); err == nil {
		t.Fatal("expected oversized dstLen error")
	}
}

func FuzzDecodeBlock(f *testing.F) {
	f.Add(uint16(0), []byte{})
	f.Add(uint16(16), []byte("hello world"))
	src := codecSamples()["text"][:2048]
	f.Add(uint16(len(src)), EncodeBlock(src, LevelBalanced))
	f.Fuzz(func(t *testing.T, dstLen uint16, data []byte) {
		out, err := DecodeBlock(int(dstLen), data)
		if err == nil && len(out) != int(dstLen) {
			t.Fatalf("nil error with len %d, want %d", len(out), dstLen)
		}
	})
}
