package rar

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// buildRAR2LZStream constructs a RAR 2.x LZ block whose Huffman tables use
// uniform code lengths for each alphabet, allowing the test to encode symbols
// as their plain index values.
func buildRAR2LZStream(body func(w *bitWriter)) []byte {
	var w bitWriter
	w.writeBits(0, 1) // LZ block (not audio)
	w.writeBits(0, 1) // reset the code length table
	// 19 four-bit lengths for the code-length alphabet. Symbols 5, 6 and 9
	// have length 2, giving canonical codes 5->00, 6->01, 9->10.
	for i := 0; i < 19; i++ {
		if i == 5 || i == 6 || i == 9 {
			w.writeBits(2, 4)
		} else {
			w.writeBits(0, 4)
		}
	}
	// Table for main (length 9), offset (length 6) and length (length 5)
	// alphabets. Codes: length 5 -> 00, length 6 -> 01, length 9 -> 10.
	for i := 0; i < 298; i++ {
		w.writeBits(2, 2)
	}
	for i := 0; i < 48; i++ {
		w.writeBits(1, 2)
	}
	for i := 0; i < 28; i++ {
		w.writeBits(0, 2)
	}
	if body != nil {
		body(&w)
	}
	w.align()
	return w.bytes()
}

func rar2LZBody(w *bitWriter) {
	for _, c := range []byte("abcde") {
		w.writeBits(uint64(c), 9)
	}
	// Short offset symbol 261 (i=0): base 0, 2 extra bits = 2 -> offset 3,
	// length 2.
	w.writeBits(261, 9)
	w.writeBits(2, 2)
	// Symbol 256 repeats the previous length and offset.
	w.writeBits(256, 9)
	// Offset symbol 270 (i=0): length slot 0 (length 3), offset slot 4
	// (base 4 + 1 extra bit 0 -> offset 5).
	w.writeBits(270, 9)
	w.writeBits(4, 6)
	w.writeBits(0, 1)
	// Length symbol 257 (i=0): length slot 10 -> 12 + 2 + 1 extra bit (1) = 15.
	w.writeBits(257, 9)
	w.writeBits(10, 5)
	w.writeBits(1, 1)
	// End of block.
	w.writeBits(269, 9)
}

func TestSyntheticRAR2LZ(t *testing.T) {
	exp := expectedLZ(t)
	packed := buildRAR2LZStream(rar2LZBody)
	arc := buildRAR3Archive("r2.txt", packed, exp, uint32(len(exp)), 20, 0x33)
	rd, err := NewReader(bytes.NewReader(arc), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	h, err := rd.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if h.Name != "r2.txt" || h.UnPackedSize != int64(len(exp)) {
		t.Errorf("header = %+v", h)
	}
	got, err := io.ReadAll(rd)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, exp) {
		t.Errorf("decoded %q, want %q", got, exp)
	}
	if _, err := rd.Next(); err != io.EOF {
		t.Errorf("Next after entry = %v, want io.EOF", err)
	}
}

func TestSyntheticRAR2UnknownSizeUnsupported(t *testing.T) {
	exp := expectedLZ(t)
	packed := buildRAR2LZStream(rar2LZBody)
	arc := buildRAR3Archive("r2u.txt", packed, exp, 0xFFFFFFFF, 26, 0x33)
	rd, err := NewReader(bytes.NewReader(arc), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	if _, err := rd.Next(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Next = %v, want ErrUnsupported", err)
	}
}
