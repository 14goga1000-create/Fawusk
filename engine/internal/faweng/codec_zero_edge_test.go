package faweng

import "testing"

func TestDecodeBlockZeroValidatesData(t *testing.T) {
	if out, err := DecodeBlock(0, nil); err != nil || len(out) != 0 {
		t.Fatalf("canonical empty block: err=%v out=%d", err, len(out))
	}
	if _, err := DecodeBlock(0, []byte{1, 2, 3, 4}); err == nil {
		t.Fatal("short data must be rejected")
	}
	if _, err := DecodeBlock(0, []byte{0, 0, 0, 0, 0, 255}); err == nil {
		t.Fatal("garbage data must be rejected")
	}
	enc := EncodeBlock(nil, LevelFast)
	if out, err := DecodeBlock(0, enc); err != nil || len(out) != 0 {
		t.Fatalf("empty roundtrip: len(enc)=%d err=%v out=%d", len(enc), err, len(out))
	}
	if got := EncodeBlock([]byte{}, LevelBest); len(got) != 0 {
		t.Fatalf("empty encode returned %d bytes, want 0", len(got))
	}
}
