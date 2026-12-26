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
	var b [8]byte
	PutUint32LE(b[:4], 0x11223344)
	if Uint32LE(b[:4]) != 0x11223344 {
		t.Fatalf("uint32 helper mismatch")
	}
	PutUint64LE(b[:], 0x0102030405060708)
	if Uint64LE(b[:]) != 0x0102030405060708 || Uint16LE([]byte{0x34, 0x12}) != 0x1234 {
		t.Fatalf("uint64/uint16 helpers mismatch")
	}
}
