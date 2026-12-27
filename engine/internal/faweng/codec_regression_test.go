package faweng

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestDecodeBlockEdgeRegressions(t *testing.T) {
	if _, err := DecodeBlock(-1, nil); err == nil {
		t.Fatal("negative dstLen accepted")
	}
	if _, err := DecodeBlock(MaxBlockSize+1, nil); err == nil {
		t.Fatal("oversized dstLen accepted")
	}
	rng := rand.New(rand.NewSource(2121))
	cases := [][]byte{
		nil,
		[]byte("a"),
		[]byte("abc"),
		bytes.Repeat([]byte("repeat block data "), 64),
	}
	tail := make([]byte, 4096)
	rng.Read(tail)
	cases = append(cases, tail)
	for _, level := range []Level{LevelFast, LevelBalanced, LevelBest} {
		for i, src := range cases {
			enc := EncodeBlock(src, level)
			got, err := DecodeBlock(len(src), enc)
			if err != nil || !bytes.Equal(got, src) {
				t.Fatalf("roundtrip level=%v case=%d: len=%d err=%v got=%d", level, i, len(src), err, len(got))
			}
			for cut := 0; cut < len(enc) && cut < 16; cut++ {
				_, _ = DecodeBlock(len(src), enc[:cut])
			}
		}
	}
	bad := make([]byte, 64)
	rng.Read(bad)
	for i := 0; i < 64; i++ {
		_, _ = DecodeBlock(128, bad[:i])
	}
}
