package lzma

import (
	"bytes"
	"io"
	"testing"
)

func encTestChunk(data []byte) []byte {
	payload, prop := CompressLZMA2Chunk(data, 65536)
	if payload == nil {
		return nil
	}
	n := len(data)
	c := len(payload)
	out := []byte{byte(0xE0) | byte((n-1)>>16), byte((n - 1) >> 8), byte(n - 1), byte((c - 1) >> 8), byte(c - 1), prop}
	out = append(out, payload...)
	out = append(out, 0x00)
	return out
}

func TestEncSimpleRoundtrip(t *testing.T) {
	inputs := [][]byte{
		[]byte("a"),
		[]byte("aa"),
		[]byte("aaaaaaaaaa"),
		[]byte("ABCDEFGHABCDEFGH"),
		bytes.Repeat([]byte("ABCDEFGH"), 200),
		bytes.Repeat([]byte("the quick brown fox jumps over the lazy dog "), 100),
	}
	for i, in := range inputs {
		stream := encTestChunk(in)
		if stream == nil {
			if i >= 4 {
				t.Fatalf("case %d: not compressed", i)
			}
			continue
		}
		dec, err := NewLZMA2Decoder(bytes.NewReader(stream), 65536, int64(len(in)), DecodeOptions{})
		if err != nil {
			t.Fatalf("case %d: init: %v", i, err)
		}
		got, err := io.ReadAll(dec)
		if err != nil {
			t.Fatalf("case %d: decode: %v stream=%x got=%x len=%d want=%d", i, err, stream, got, len(got), len(in))
		}
		if !bytes.Equal(got, in) {
			for j := 0; j < len(got) && j < len(in); j++ {
				if got[j] != in[j] {
					t.Fatalf("case %d: mismatch at %d got=%q want=%q", i, j, got[j], in[j])
				}
			}
			t.Fatalf("case %d: len mismatch got %d want %d", i, len(got), len(in))
		}
	}
}
