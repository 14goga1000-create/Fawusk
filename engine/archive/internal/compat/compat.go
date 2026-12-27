package compat

import (
	"engine/v2/internal/checksum"
	"engine/v2/internal/encode"
)

// Stdlib seam for engine v1.0 archive: checksum/encoding now go through
// engine internal packages (zero stdlib imports).
func SHA256Sum(b []byte) [32]byte { return checksum.Sum256(b) }

func NewSHA256() *checksum.SHA256 { return checksum.NewSHA256() }

func CRC32IEEE(b []byte) uint32 { return checksum.CRC32IEEE(b) }

func HexEncode(b []byte) string { return encode.HexEncode(b) }

func Uint16LE(b []byte) uint16 { return encode.Uint16LE(b) }

func Uint32LE(b []byte) uint32 { return encode.Uint32LE(b) }

func Uint64LE(b []byte) uint64 { return encode.Uint64LE(b) }

func PutUint16LE(b []byte, v uint16) { encode.PutUint16LE(b, v) }

func PutUint32LE(b []byte, v uint32) { encode.PutUint32LE(b, v) }

func PutUint64LE(b []byte, v uint64) { encode.PutUint64LE(b, v) }
