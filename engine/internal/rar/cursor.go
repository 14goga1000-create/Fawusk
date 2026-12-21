package rar

import "encoding/binary"

// cursor is a bounds-checked reader over a header byte slice.
type cursor struct{ b []byte }

func (c *cursor) rem() int { return len(c.b) }

func (c *cursor) rest() []byte { return c.b }

func (c *cursor) take(n int) []byte {
	if n <= 0 {
		return nil
	}
	if n > len(c.b) {
		n = len(c.b)
	}
	out := c.b[:n]
	c.b = c.b[n:]
	return out
}

func (c *cursor) u8() (byte, bool) {
	if len(c.b) < 1 {
		return 0, false
	}
	v := c.b[0]
	c.b = c.b[1:]
	return v, true
}

func (c *cursor) u16() (uint16, bool) {
	if len(c.b) < 2 {
		return 0, false
	}
	v := binary.LittleEndian.Uint16(c.b)
	c.b = c.b[2:]
	return v, true
}

func (c *cursor) u32() (uint32, bool) {
	if len(c.b) < 4 {
		return 0, false
	}
	v := binary.LittleEndian.Uint32(c.b)
	c.b = c.b[4:]
	return v, true
}

// vint decodes an unsigned 7-bit little-endian varint with continuation bits.
func (c *cursor) vint() (uint64, bool) {
	var v uint64
	var shift uint
	for i := 0; i < 10; i++ {
		if len(c.b) == 0 {
			return 0, false
		}
		b := c.b[0]
		c.b = c.b[1:]
		if shift == 63 && b > 1 {
			return 0, false
		}
		v |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return v, true
		}
		shift += 7
	}
	return 0, false
}
