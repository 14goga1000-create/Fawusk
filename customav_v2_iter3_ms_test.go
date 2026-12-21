package main

import (
	"bytes"
	"testing"
)

func TestV2Iter3OVBADecompress(t *testing.T) {
	// Compressed chunk: flag=0x02 (literal 'A' then copy offset=1 length=18).
	comp := []byte{0x01, 0x03, 0xB0, 0x02, 'A', 0x00, 0xF0}
	out, ok := avV2OVBADecompress(comp, avV2OVBAMaxStream)
	if !ok || len(out) != 19 || string(out) != string(bytes.Repeat([]byte("A"), 19)) {
		t.Fatalf("compressed chunk decode: ok=%v len=%d out=%q", ok, len(out), out)
	}
	// Raw chunk: 4096 bytes copied verbatim.
	raw := bytes.Repeat([]byte("R"), 4096)
	rawStream := append([]byte{0x01, 0xFF, 0x3F}, raw...)
	out, ok = avV2OVBADecompress(rawStream, avV2OVBAMaxStream)
	if !ok || !bytes.Equal(out, raw) {
		t.Fatalf("raw chunk decode: ok=%v len=%d", ok, len(out))
	}
	// Truncated / invalid streams must fail safely.
	for _, bad := range [][]byte{nil, {0x02}, {0x01}, {0x01, 0xFF}, {0x01, 0x03, 0xB0, 0x02, 'A'}} {
		if _, ok := avV2OVBADecompress(bad, avV2OVBAMaxStream); ok {
			t.Fatalf("invalid stream accepted: %x", bad)
		}
	}
}
