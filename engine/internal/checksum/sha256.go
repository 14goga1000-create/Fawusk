// Package checksum provides self-contained streaming hash and checksum
// primitives (SHA-256, MD5, CRC-32, CRC-64 and XXH64) implemented without
// dependencies on the Go standard library.
package checksum

const (
	// SHA256Size is the size of a SHA-256 checksum in bytes.
	SHA256Size = 32
	// SHA256BlockSize is the block size of SHA-256 in bytes.
	SHA256BlockSize = 64
)

// SHA256 is a streaming SHA-256 hash state. The zero value is not ready for
// use; call NewSHA256 or Reset.
type SHA256 struct {
	h   [8]uint32
	x   [SHA256BlockSize]byte
	nx  int
	len uint64
}

// NewSHA256 returns a new SHA-256 hash state.
func NewSHA256() *SHA256 {
	d := new(SHA256)
	d.Reset()
	return d
}

// Reset restores the state to the SHA-256 initial hash value.
func (d *SHA256) Reset() {
	d.h = [8]uint32{
		0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
		0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
	}
	d.nx = 0
	d.len = 0
}

// Size returns the digest size in bytes (32).
func (d *SHA256) Size() int { return SHA256Size }

// BlockSize returns the block size in bytes (64).
func (d *SHA256) BlockSize() int { return SHA256BlockSize }

// Write absorbs p into the running state. It always returns len(p), nil and
// never retains p.
func (d *SHA256) Write(p []byte) (int, error) {
	nn := len(p)
	d.len += uint64(nn)
	if d.nx > 0 {
		n := copy(d.x[d.nx:], p)
		d.nx += n
		if d.nx == SHA256BlockSize {
			sha256ProcessBlocks(&d.h, d.x[:])
			d.nx = 0
		}
		p = p[n:]
	}
	if len(p) >= SHA256BlockSize {
		n := len(p) &^ (SHA256BlockSize - 1)
		sha256ProcessBlocks(&d.h, p[:n])
		p = p[n:]
	}
	if len(p) > 0 {
		d.nx = copy(d.x[:], p)
	}
	return nn, nil
}

// Sum appends the current digest to b without changing the hash state.
func (d *SHA256) Sum(b []byte) []byte {
	d0 := *d
	digest := d0.checkSum()
	return append(b, digest[:]...)
}

// checkSum finalizes a copy of d and returns the digest.
func (d *SHA256) checkSum() [SHA256Size]byte {
	c := *d
	bits := c.len << 3
	var pad [SHA256BlockSize]byte
	pad[0] = 0x80
	if c.nx < 56 {
		c.Write(pad[:56-c.nx])
	} else {
		c.Write(pad[:SHA256BlockSize-c.nx])
		c.Write(pad[1:57]) // 56 zero bytes for the extra block
	}
	var length [8]byte
	for i := 0; i < 8; i++ {
		length[7-i] = byte(bits >> (8 * i))
	}
	c.Write(length[:])
	var out [SHA256Size]byte
	for i, v := range c.h {
		out[4*i] = byte(v >> 24)
		out[4*i+1] = byte(v >> 16)
		out[4*i+2] = byte(v >> 8)
		out[4*i+3] = byte(v)
	}
	return out
}

// Sum256 returns the SHA-256 checksum of data.
func Sum256(data []byte) [SHA256Size]byte {
	var d SHA256
	d.Reset()
	d.Write(data)
	return d.checkSum()
}

// sha256ProcessBlocks compresses len(p)/64 complete blocks into h. It uses
// the amd64 SHA-NI assembly path when available and the unrolled scalar Go
// implementation otherwise. len(p) must be a non-zero multiple of 64.
func sha256ProcessBlocks(h *[8]uint32, p []byte) {
	if sha256HasSHANI {
		sha256BlocksSHANI(h, p)
		return
	}
	sha256BlocksGo(h, p)
}
