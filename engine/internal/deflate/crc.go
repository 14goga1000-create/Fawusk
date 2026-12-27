package deflate

import "engine/v2/internal/checksum"

var crcTable [256]uint32

func init() {
	for i := 0; i < 256; i++ {
		c := uint32(i)
		for k := 0; k < 8; k++ {
			if c&1 != 0 {
				c = 0xedb88320 ^ (c >> 1)
			} else {
				c >>= 1
			}
		}
		crcTable[i] = c
	}
}

// CRC-32 (IEEE 802.3, reflected polynomial 0xEDB88320) is provided by the
// internal checksum package (slicing-by-16); Adler-32 is kept local so
// gzip/zlib wrappers do not depend on hash/adler32 or hash/crc32.

// crc32Update returns the CRC-32 of the concatenation of the bytes already
// represented by crc and p. The zero value is the initial CRC.
func crc32Update(crc uint32, p []byte) uint32 {
	return checksum.CRC32IEEEUpdate(crc, p)
}

// adler32Update returns the Adler-32 of the concatenation of the bytes already
// represented by a and p. The initial value is 1.
func adler32Update(a uint32, p []byte) uint32 {
	const mod = 65521
	s1 := a & 0xffff
	s2 := a >> 16
	for len(p) > 0 {
		n := len(p)
		if n > 5552 { // largest chunk that cannot overflow 32-bit s2
			n = 5552
		}
		for _, b := range p[:n] {
			s1 += uint32(b)
			s2 += s1
		}
		s1 %= mod
		s2 %= mod
		p = p[n:]
	}
	return s2<<16 | s1
}
