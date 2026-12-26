package lzma

import (
	"bytes"
	"io"
	"testing"
)

func BenchmarkLZMA2Encode64KiB(b *testing.B) {
	in := lzBenchText()
	b.ReportAllocs()
	b.SetBytes(int64(len(in)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, prop := CompressLZMA2Chunk(in, 65536)
		if out == nil || prop != lzProp {
			b.Fatal("encode failed")
		}
	}
}

func BenchmarkLZMA2Decode64KiB(b *testing.B) {
	in := lzBenchText()
	stream := encTestChunk(in)
	if stream == nil {
		b.Fatal("encode failed")
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(in)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dec, err := NewLZMA2Decoder(bytes.NewReader(stream), 65536, int64(len(in)), DecodeOptions{})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, dec); err != nil {
			b.Fatal(err)
		}
	}
}
