package encode

// MaxVarintLen64 is the maximum number of bytes in an unsigned varint
// encoding a uint64 (10).
const MaxVarintLen64 = 10

// Uvarint decodes an unsigned varint from b using the same wire format and
// return convention as encoding/binary.Uvarint:
//
//   - n > 0: value and the number of bytes consumed.
//   - n == 0: b is too small to hold a complete varint (more bytes may follow).
//   - n < 0: the varint overflows 64 bits; n is the negative number of bytes
//     read (-(10+1) for the 11-byte case, or -10 when the tenth byte is > 1).
//
// It never panics, even on empty or truncated input.
func Uvarint(b []byte) (uint64, int) {
	var x uint64
	var s uint
	for i, c := range b {
		if i == MaxVarintLen64 {
			return 0, -(i + 1)
		}
		if c < 0x80 {
			if i == MaxVarintLen64-1 && c > 1 {
				return 0, -(i + 1)
			}
			return x | uint64(c)<<s, i + 1
		}
		x |= uint64(c&0x7f) << s
		s += 7
	}
	return 0, 0
}

// AppendUvarint appends the unsigned varint encoding of v to dst and returns
// the extended slice.
func AppendUvarint(dst []byte, v uint64) []byte {
	for v >= 0x80 {
		dst = append(dst, byte(v)|0x80)
		v >>= 7
	}
	return append(dst, byte(v))
}

// PutUvarint64 writes the unsigned varint encoding of v into buf and returns
// the number of bytes written. It panics with a descriptive message if buf is
// too small; use AppendUvarint when the destination grows dynamically.
func PutUvarint64(buf []byte, v uint64) int {
	i := 0
	for v >= 0x80 {
		if i >= len(buf) {
			panic("encode: PutUvarint64: buffer too small")
		}
		buf[i] = byte(v) | 0x80
		v >>= 7
		i++
	}
	if i >= len(buf) {
		panic("encode: PutUvarint64: buffer too small")
	}
	buf[i] = byte(v)
	return i + 1
}

// Uint16LE decodes a little-endian uint16 from the first two bytes of b.
// It panics if len(b) < 2, matching the contract of encoding/binary; callers
// parsing untrusted data must bounds-check first.
func Uint16LE(b []byte) uint16 {
	_ = b[1]
	return uint16(b[0]) | uint16(b[1])<<8
}

// Uint16BE decodes a big-endian uint16 from the first two bytes of b.
// It panics if len(b) < 2.
func Uint16BE(b []byte) uint16 {
	_ = b[1]
	return uint16(b[0])<<8 | uint16(b[1])
}

// PutUint16LE writes v to the first two bytes of b in little-endian order.
// It panics if len(b) < 2.
func PutUint16LE(b []byte, v uint16) {
	_ = b[1]
	b[0] = byte(v)
	b[1] = byte(v >> 8)
}

// PutUint16BE writes v to the first two bytes of b in big-endian order.
// It panics if len(b) < 2.
func PutUint16BE(b []byte, v uint16) {
	_ = b[1]
	b[0] = byte(v >> 8)
	b[1] = byte(v)
}

// Uint32LE decodes a little-endian uint32 from the first four bytes of b.
// It panics if len(b) < 4.
func Uint32LE(b []byte) uint32 {
	_ = b[3]
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// Uint32BE decodes a big-endian uint32 from the first four bytes of b.
// It panics if len(b) < 4.
func Uint32BE(b []byte) uint32 {
	_ = b[3]
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

// PutUint32LE writes v to the first four bytes of b in little-endian order.
// It panics if len(b) < 4.
func PutUint32LE(b []byte, v uint32) {
	_ = b[3]
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
}

// PutUint32BE writes v to the first four bytes of b in big-endian order.
// It panics if len(b) < 4.
func PutUint32BE(b []byte, v uint32) {
	_ = b[3]
	b[0] = byte(v >> 24)
	b[1] = byte(v >> 16)
	b[2] = byte(v >> 8)
	b[3] = byte(v)
}

// Uint64LE decodes a little-endian uint64 from the first eight bytes of b.
// It panics if len(b) < 8.
func Uint64LE(b []byte) uint64 {
	_ = b[7]
	return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56
}

// Uint64BE decodes a big-endian uint64 from the first eight bytes of b.
// It panics if len(b) < 8.
func Uint64BE(b []byte) uint64 {
	_ = b[7]
	return uint64(b[0])<<56 | uint64(b[1])<<48 | uint64(b[2])<<40 | uint64(b[3])<<32 |
		uint64(b[4])<<24 | uint64(b[5])<<16 | uint64(b[6])<<8 | uint64(b[7])
}

// PutUint64LE writes v to the first eight bytes of b in little-endian order.
// It panics if len(b) < 8.
func PutUint64LE(b []byte, v uint64) {
	_ = b[7]
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
	b[4] = byte(v >> 32)
	b[5] = byte(v >> 40)
	b[6] = byte(v >> 48)
	b[7] = byte(v >> 56)
}

// PutUint64BE writes v to the first eight bytes of b in big-endian order.
// It panics if len(b) < 8.
func PutUint64BE(b []byte, v uint64) {
	_ = b[7]
	b[0] = byte(v >> 56)
	b[1] = byte(v >> 48)
	b[2] = byte(v >> 40)
	b[3] = byte(v >> 32)
	b[4] = byte(v >> 24)
	b[5] = byte(v >> 16)
	b[6] = byte(v >> 8)
	b[7] = byte(v)
}
