package lzma

import (
	"bytes"
	"testing"
)

func lzBenchText() []byte {
	var b bytes.Buffer
	line := []byte("the quick brown fox jumps over the lazy dog 0123456789 alpha beta gamma delta\n")
	for b.Len()+len(line) <= 65536 {
		b.Write(line)
	}
	for b.Len() < 65536 {
		b.WriteByte('x')
	}
	return b.Bytes()
}

func TestEncRatioText(t *testing.T) {
	in := lzBenchText()
	out, prop := CompressLZMA2Chunk(in, 65536)
	if out == nil || prop != lzProp {
		t.Fatalf("not compressed: out=%d prop=%#x", len(out), prop)
	}
	if len(out) >= len(in)/2 {
		t.Fatalf("ratio too weak: got %d want < %d", len(out), len(in)/2)
	}
}
