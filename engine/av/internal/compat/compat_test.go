package compat

import "testing"

func TestCompatVectors(t *testing.T) {
	s := SHA256Sum([]byte("abc"))
	if HexEncode(s[:]) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("sha256 mismatch")
	}
	if CRC32IEEE([]byte("123456789")) != 0xcbf43926 {
		t.Fatalf("crc32 mismatch")
	}
	if got, err := HexDecode("616263"); err != nil || string(got) != "abc" {
		t.Fatalf("hex decode: %v %q", err, got)
	}
	if got, err := Base64Decode("YWJj"); err != nil || string(got) != "abc" {
		t.Fatalf("base64 decode: %v %q", err, got)
	}
	if got, err := Base64DecodeRaw("YWJj"); err != nil || string(got) != "abc" {
		t.Fatalf("base64 raw decode: %v %q", err, got)
	}
}
