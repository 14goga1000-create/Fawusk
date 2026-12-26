package xz

import (
	"bytes"
	"io"
	"testing"
)

func xzBenchText() []byte {
	line := []byte("the quick brown fox jumps over the lazy dog 0123456789\n")
	out := make([]byte, 0, 128<<10)
	for len(out) < 128<<10 {
		out = append(out, line...)
	}
	return out[:128<<10]
}

func xzCompress(tb testing.TB, in []byte) []byte {
	var buf bytes.Buffer
	w, err := NewWriter(&buf)
	if err != nil {
		tb.Fatal(err)
	}
	if _, err := w.Write(in); err != nil {
		tb.Fatal(err)
	}
	if err := w.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

func TestWriterCompressionRatio(t *testing.T) {
	in := xzBenchText()
	out := xzCompress(t, in)
	if len(out) >= len(in)/2 {
		t.Fatalf("compression too weak: %d -> %d", len(in), len(out))
	}
	r, err := NewReader(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(got, in) {
		t.Fatalf("decode mismatch: err=%v len=%d want=%d", err, len(got), len(in))
	}
}

func BenchmarkXZEncode128KiB(b *testing.B) {
	in := xzBenchText()
	b.ReportAllocs()
	b.SetBytes(int64(len(in)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = xzCompress(b, in)
	}
}

func BenchmarkXZDecode128KiB(b *testing.B) {
	in := xzBenchText()
	out := xzCompress(b, in)
	b.ReportAllocs()
	b.SetBytes(int64(len(in)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, err := NewReader(bytes.NewReader(out))
		if err != nil {
			b.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, r); err != nil {
			b.Fatal(err)
		}
	}
}
