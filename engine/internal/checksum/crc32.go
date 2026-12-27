package checksum

// CRC-32 polynomials in reflected bit order.
const (
	crc32PolyIEEE uint32 = 0xedb88320 // CRC-32/IEEE 802.3, check value 0xcbf43926
	crc32PolyC    uint32 = 0x82f63b78 // CRC-32C (Castagnoli), check value 0xe3069283
)

// crc32Tables holds slicing-by-16 lookup tables: t[0] applies one zero step,
// t[k] applies k+1 zero steps (t[k] = T^(k+1)). Folding sixteen input bytes at
// once uses t[15] down to t[0].
type crc32Tables [16][256]uint32

var (
	crc32IEEETables = makeCRC32Tables(crc32PolyIEEE)
	crc32CTables    = makeCRC32Tables(crc32PolyC)
)

func makeCRC32Tables(poly uint32) *crc32Tables {
	t := new(crc32Tables)
	for i := 0; i < 256; i++ {
		c := uint32(i)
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

// crc32Update folds p into an already-inverted running CRC. Callers pass
// ^crc in and invert the result themselves.
func crc32Update(crc uint32, t *crc32Tables, p []byte) uint32 {
	for len(p) >= 16 {
		x := crc ^ (uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 | uint32(p[3])<<24)
		crc = t[15][byte(x)] ^
			t[14][byte(x>>8)] ^
			t[13][byte(x>>16)] ^
			t[12][byte(x>>24)] ^
			t[11][p[4]] ^
			t[10][p[5]] ^
			t[9][p[6]] ^
			t[8][p[7]] ^
			t[7][p[8]] ^
			t[6][p[9]] ^
			t[5][p[10]] ^
			t[4][p[11]] ^
			t[3][p[12]] ^
			t[2][p[13]] ^
			t[1][p[14]] ^
			t[0][p[15]]
		p = p[16:]
	}
	for len(p) >= 8 {
		x := crc ^ (uint32(p[0]) | uint32(p[1])<<8 | uint32(p[2])<<16 | uint32(p[3])<<24)
		crc = t[7][byte(x)] ^
			t[6][byte(x>>8)] ^
			t[5][byte(x>>16)] ^
			t[4][byte(x>>24)] ^
			t[3][p[4]] ^
			t[2][p[5]] ^
			t[1][p[6]] ^
			t[0][p[7]]
		p = p[8:]
	}
	for _, v := range p {
		crc = t[0][byte(crc)^v] ^ (crc >> 8)
	}
	return crc
}

// CRC32IEEE returns the CRC-32/IEEE checksum of data.
func CRC32IEEE(data []byte) uint32 {
	return ^crc32Update(^uint32(0), crc32IEEETables, data)
}

// CRC32IEEEUpdate continues a CRC-32/IEEE checksum: pass the previous result
// and the next chunk of data.
func CRC32IEEEUpdate(crc uint32, data []byte) uint32 {
	return ^crc32Update(^crc, crc32IEEETables, data)
}

// CRC32C returns the CRC-32C (Castagnoli) checksum of data.
func CRC32C(data []byte) uint32 {
	return ^crc32Update(^uint32(0), crc32CTables, data)
}

// CRC32CUpdate continues a CRC-32C checksum: pass the previous result and the
// next chunk of data.
func CRC32CUpdate(crc uint32, data []byte) uint32 {
	return ^crc32Update(^crc, crc32CTables, data)
}

// CRC32Hash is a streaming CRC-32 state using either the IEEE or Castagnoli
// polynomial. Use NewCRC32IEEE or NewCRC32C to create one.
type CRC32Hash struct {
	crc uint32
	t   *crc32Tables
}

// NewCRC32IEEE returns a streaming CRC-32/IEEE state.
func NewCRC32IEEE() *CRC32Hash {
	h := &CRC32Hash{t: crc32IEEETables}
	h.Reset()
	return h
}

// NewCRC32C returns a streaming CRC-32C (Castagnoli) state.
func NewCRC32C() *CRC32Hash {
	h := &CRC32Hash{t: crc32CTables}
	h.Reset()
	return h
}

// Reset restores the state to an empty CRC.
func (h *CRC32Hash) Reset() {
	h.crc = 0xffffffff
}

// Size returns the checksum size in bytes (4).
func (h *CRC32Hash) Size() int { return 4 }

// BlockSize returns the block size in bytes (1).
func (h *CRC32Hash) BlockSize() int { return 1 }

// Write absorbs p into the running checksum. It always returns len(p), nil.
func (h *CRC32Hash) Write(p []byte) (int, error) {
	h.crc = crc32Update(h.crc, h.t, p)
	return len(p), nil
}

// Sum32 returns the current checksum without changing the state.
func (h *CRC32Hash) Sum32() uint32 {
	return ^h.crc
}

// Sum appends the current checksum to b in big-endian order and returns the
// extended slice. It does not change the state.
func (h *CRC32Hash) Sum(b []byte) []byte {
	v := h.Sum32()
	return append(b, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}
