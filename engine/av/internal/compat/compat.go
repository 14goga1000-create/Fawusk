package compat

import (
	"engine/v2/internal/checksum"
	"engine/v2/internal/encode"
)

// Stdlib seam for engine v1.0. Checksum/encoding go through engine internal
// packages (zero stdlib imports); JSON moved to engine/internal/json with
// manual mapping in signatures.go.
func SHA256Sum(b []byte) [32]byte { return checksum.Sum256(b) }

func NewSHA256() *checksum.SHA256 { return checksum.NewSHA256() }

func CRC32IEEE(b []byte) uint32 { return checksum.CRC32IEEE(b) }

func HexEncode(b []byte) string { return encode.HexEncode(b) }

func HexDecode(s string) ([]byte, error) { return encode.HexDecode(s) }

func Base64Decode(s string) ([]byte, error) { return encode.Base64Decode(s) }

func Base64DecodeRaw(s string) ([]byte, error) { return encode.Base64DecodeRaw(s) }
