package checksum

// MD5 parameters (RFC 1321).
const (
	// MD5Size is the size of an MD5 digest in bytes.
	MD5Size = 16
	// MD5BlockSize is the block size of MD5 in bytes.
	MD5BlockSize = 64
)

// md5K holds the RFC 1321 sine-derived constants: K[i] = floor(abs(sin(i+1)) * 2^32).
var md5K = [64]uint32{
	0xd76aa478, 0xe8c7b756, 0x242070db, 0xc1bdceee,
	0xf57c0faf, 0x4787c62a, 0xa8304613, 0xfd469501,
	0x698098d8, 0x8b44f7af, 0xffff5bb1, 0x895cd7be,
	0x6b901122, 0xfd987193, 0xa679438e, 0x49b40821,
	0xf61e2562, 0xc040b340, 0x265e5a51, 0xe9b6c7aa,
	0xd62f105d, 0x02441453, 0xd8a1e681, 0xe7d3fbc8,
	0x21e1cde6, 0xc33707d6, 0xf4d50d87, 0x455a14ed,
	0xa9e3e905, 0xfcefa3f8, 0x676f02d9, 0x8d2a4c8a,
	0xfffa3942, 0x8771f681, 0x6d9d6122, 0xfde5380c,
	0xa4beea44, 0x4bdecfa9, 0xf6bb4b60, 0xbebfbc70,
	0x289b7ec6, 0xeaa127fa, 0xd4ef3085, 0x04881d05,
	0xd9d4d039, 0xe6db99e5, 0x1fa27cf8, 0xc4ac5665,
	0xf4292244, 0x432aff97, 0xab9423a7, 0xfc93a039,
	0x655b59c3, 0x8f0ccc92, 0xffeff47d, 0x85845dd1,
	0x6fa87e4f, 0xfe2ce6e0, 0xa3014314, 0x4e0811a1,
	0xf7537e82, 0xbd3af235, 0x2ad7d2bb, 0xeb86d391,
}

// md5S holds the per-round left rotation amounts.
var md5S = [64]uint8{
	7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22, 7, 12, 17, 22,
	5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20, 5, 9, 14, 20,
	4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23, 4, 11, 16, 23,
	6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21, 6, 10, 15, 21,
}

// MD5 is a streaming MD5 state. Its zero value is not ready for use; obtain
// one from NewMD5 or call Reset. MD5 is provided for checksums and legacy
// formats only; it is not cryptographically collision resistant.
type MD5 struct {
	s   [4]uint32
	x   [MD5BlockSize]byte
	nx  int
	len uint64 // number of bytes written so far
}

// NewMD5 returns a fresh MD5 state.
func NewMD5() *MD5 {
	d := new(MD5)
	d.Reset()
	return d
}

// Reset restores the state to the MD5 initial value so it can be reused.
func (d *MD5) Reset() {
	d.s = [4]uint32{0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476}
	d.nx = 0
	d.len = 0
}

// Size returns the digest size in bytes (16).
func (d *MD5) Size() int { return MD5Size }

// BlockSize returns the block size in bytes (64).
func (d *MD5) BlockSize() int { return MD5BlockSize }

// Write absorbs p into the running state. It always returns len(p), nil and
// never retains a reference to p.
func (d *MD5) Write(p []byte) (int, error) {
	nn := len(p)
	d.len += uint64(nn)
	if d.nx > 0 {
		n := copy(d.x[d.nx:], p)
		d.nx += n
		if d.nx == MD5BlockSize {
			md5Block(&d.s, d.x[:])
			d.nx = 0
		}
		p = p[n:]
	}
	for len(p) >= MD5BlockSize {
		md5Block(&d.s, p[:MD5BlockSize])
		p = p[MD5BlockSize:]
	}
	if len(p) > 0 {
		d.nx = copy(d.x[:], p)
	}
	return nn, nil
}

// Sum appends the current digest to b and returns the extended slice. It does
// not change the state, so more data may be written afterwards.
func (d *MD5) Sum(b []byte) []byte {
	digest := d.checkSum()
	return append(b, digest[:]...)
}

// checkSum finalizes a copy of the state and returns the raw digest.
func (d *MD5) checkSum() [MD5Size]byte {
	c := *d
	bits := c.len << 3
	var pad [MD5BlockSize]byte
	pad[0] = 0x80
	if c.nx < 56 {
		c.Write(pad[:56-c.nx])
	} else {
		c.Write(pad[:MD5BlockSize-c.nx])
		c.Write(pad[1:57]) // 56 zero bytes for the extra block
	}
	var length [8]byte
	length[0] = byte(bits)
	length[1] = byte(bits >> 8)
	length[2] = byte(bits >> 16)
	length[3] = byte(bits >> 24)
	length[4] = byte(bits >> 32)
	length[5] = byte(bits >> 40)
	length[6] = byte(bits >> 48)
	length[7] = byte(bits >> 56)
	c.Write(length[:])

	var out [MD5Size]byte
	for i, v := range c.s {
		out[4*i] = byte(v)
		out[4*i+1] = byte(v >> 8)
		out[4*i+2] = byte(v >> 16)
		out[4*i+3] = byte(v >> 24)
	}
	return out
}

// SumMD5 returns the MD5 digest of data in one call.
func SumMD5(data []byte) [MD5Size]byte {
	var d MD5
	d.Reset()
	d.Write(data)
	return d.checkSum()
}

// md5Block processes one 64-byte block.
func md5Block(s *[4]uint32, p []byte) {
	_ = p[63]
	var x [16]uint32
	for i := 0; i < 16; i++ {
		j := 4 * i
		x[i] = uint32(p[j]) | uint32(p[j+1])<<8 | uint32(p[j+2])<<16 | uint32(p[j+3])<<24
	}

	a, b, c, d := s[0], s[1], s[2], s[3]
	for i := 0; i < 16; i++ {
		f := (b & c) | (^b & d)
		f += a + md5K[i] + x[i]
		a, d, c = d, c, b
		sh := md5S[i]
		b += f<<sh | f>>(32-sh)
	}
	for i := 16; i < 32; i++ {
		f := (d & b) | (^d & c)
		f += a + md5K[i] + x[(5*i+1)&15]
		a, d, c = d, c, b
		sh := md5S[i]
		b += f<<sh | f>>(32-sh)
	}
	for i := 32; i < 48; i++ {
		f := b ^ c ^ d
		f += a + md5K[i] + x[(3*i+5)&15]
		a, d, c = d, c, b
		sh := md5S[i]
		b += f<<sh | f>>(32-sh)
	}
	for i := 48; i < 64; i++ {
		f := c ^ (b | ^d)
		f += a + md5K[i] + x[(7*i)&15]
		a, d, c = d, c, b
		sh := md5S[i]
		b += f<<sh | f>>(32-sh)
	}
	s[0] += a
	s[1] += b
	s[2] += c
	s[3] += d
}
