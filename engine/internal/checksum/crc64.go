package checksum

// crc64PolyECMA is the reflected form of the ECMA-182 polynomial
// 0x42f0e1eba9ea3693.
//
// Like Go's hash/crc64, this package initializes the register to all ones and
// inverts it at the end, so CRC64ECMA matches
// crc64.Checksum(data, crc64.MakeTable(crc64.ECMA)). Its check value over
// "123456789" is 0x995dc9bbdf1939fa. Note that the "init 0, xorout 0" variant
// sometimes labelled CRC-64/ECMA-182 produces 0x6c40df5f0b497347 instead and
// is intentionally not what these functions compute.
const crc64PolyECMA uint64 = 0xc96c5795d7870f42

// crc64Tables holds slicing-by-8 lookup tables. t[0] applies one zero step;
// t[k] = T^(k+1), so eight input bytes folded into a word need t[7] down to t[0].
type crc64Tables [16][256]uint64

var crc64ECMATables = makeCRC64Tables(crc64PolyECMA)

func makeCRC64Tables(poly uint64) *crc64Tables {
	t := new(crc64Tables)
	for i := 0; i < 256; i++ {
		c := uint64(i)
		for j := 0; j < 8; j++ {
			if c&1 != 0 {
				c = (c >> 1) ^ poly
			} else {
				c >>= 1
			}
		}
		t[0][i] = c
	}
	for k := 1; k < 16; k++ {
		for i := 0; i < 256; i++ {
			c := t[k-1][i]
			t[k][i] = t[0][byte(c)] ^ (c >> 8)
		}
	}
	return t
}

func crc64Update(crc uint64, t *crc64Tables, p []byte) uint64 {
	for len(p) >= 16 {
		x0 := crc ^ (uint64(p[0]) | uint64(p[1])<<8 | uint64(p[2])<<16 | uint64(p[3])<<24 |
			uint64(p[4])<<32 | uint64(p[5])<<40 | uint64(p[6])<<48 | uint64(p[7])<<56)
		x1 := uint64(p[8]) | uint64(p[9])<<8 | uint64(p[10])<<16 | uint64(p[11])<<24 |
			uint64(p[12])<<32 | uint64(p[13])<<40 | uint64(p[14])<<48 | uint64(p[15])<<56
		crc = t[15][byte(x0)] ^
			t[14][byte(x0>>8)] ^
			t[13][byte(x0>>16)] ^
			t[12][byte(x0>>24)] ^
			t[11][byte(x0>>32)] ^
			t[10][byte(x0>>40)] ^
			t[9][byte(x0>>48)] ^
			t[8][byte(x0>>56)] ^
			t[7][byte(x1)] ^
			t[6][byte(x1>>8)] ^
			t[5][byte(x1>>16)] ^
			t[4][byte(x1>>24)] ^
			t[3][byte(x1>>32)] ^
			t[2][byte(x1>>40)] ^
			t[1][byte(x1>>48)] ^
			t[0][byte(x1>>56)]
		p = p[16:]
	}
	for len(p) >= 8 {
		x := crc ^ (uint64(p[0]) | uint64(p[1])<<8 | uint64(p[2])<<16 | uint64(p[3])<<24 |
			uint64(p[4])<<32 | uint64(p[5])<<40 | uint64(p[6])<<48 | uint64(p[7])<<56)
		crc = t[7][byte(x)] ^
			t[6][byte(x>>8)] ^
			t[5][byte(x>>16)] ^
			t[4][byte(x>>24)] ^
			t[3][byte(x>>32)] ^
			t[2][byte(x>>40)] ^
			t[1][byte(x>>48)] ^
			t[0][byte(x>>56)]
		p = p[8:]
	}
	for _, v := range p {
		crc = t[0][byte(crc)^v] ^ (crc >> 8)
	}
	return crc
}

// CRC64ECMA returns the CRC-64 checksum of data using the ECMA-182
// polynomial, with the same all-ones initialization and final inversion as
// Go's hash/crc64 (see crc64PolyECMA).
func CRC64ECMA(data []byte) uint64 {
	return ^crc64Update(^uint64(0), crc64ECMATables, data)
}

// CRC64ECMAUpdate continues a CRC64ECMA checksum: pass the previous result
// and the next chunk of data.
func CRC64ECMAUpdate(crc uint64, data []byte) uint64 {
	return ^crc64Update(^crc, crc64ECMATables, data)
}

// CRC64Hash is a streaming CRC-64/ECMA-182 state. Use NewCRC64ECMA to create
// one; the zero value is not ready for use.
type CRC64Hash struct {
	crc uint64
	t   *crc64Tables
}

// NewCRC64ECMA returns a streaming CRC-64/ECMA-182 state.
func NewCRC64ECMA() *CRC64Hash {
	h := &CRC64Hash{t: crc64ECMATables}
	h.Reset()
	return h
}

// Reset restores the state to an empty CRC.
func (h *CRC64Hash) Reset() {
	h.crc = ^uint64(0)
}

// Size returns the checksum size in bytes (8).
func (h *CRC64Hash) Size() int { return 8 }

// BlockSize returns the block size in bytes (1).
func (h *CRC64Hash) BlockSize() int { return 1 }

// Write absorbs p into the running checksum. It always returns len(p), nil.
func (h *CRC64Hash) Write(p []byte) (int, error) {
	h.crc = crc64Update(h.crc, h.t, p)
	return len(p), nil
}

// Sum64 returns the current checksum without changing the state.
func (h *CRC64Hash) Sum64() uint64 {
	return ^h.crc
}

// Sum appends the current checksum to b in big-endian order and returns the
// extended slice. It does not change the state.
func (h *CRC64Hash) Sum(b []byte) []byte {
	v := h.Sum64()
	return append(b,
		byte(v>>56), byte(v>>48), byte(v>>40), byte(v>>32),
		byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}
