package faw5

import (
	"io"
)

var faw5Gear [256]uint64

func init() {
	x := uint64(0x9e3779b97f4a7c15)
	next := func() uint64 {
		x += 0x9e3779b97f4a7c15
		z := x
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		return z ^ (z >> 31)
	}
	for i := range faw5Gear {
		faw5Gear[i] = next()
	}
}

type chunkCutter struct {
	min, avg, max int
	mask          uint64
}

func newChunkCutter(min, avg, max int) chunkCutter {
	bits := uint(0)
	for (uint64(1)<<bits) < uint64(avg) && bits < 62 {
		bits++
	}
	var mask uint64
	if bits > 0 {
		mask = (uint64(1) << bits) - 1
	}
	return chunkCutter{min: min, avg: avg, max: max, mask: mask}
}

func (c chunkCutter) cut(buf []byte) int {
	limit := len(buf)
	if limit > c.max {
		limit = c.max
	}
	if limit <= c.min {
		return limit
	}
	var h uint64
	for i := 0; i < limit; i++ {
		h = (h << 1) + faw5Gear[buf[i]]
		if i+1 >= c.min && h&c.mask == 0 {
			return i + 1
		}
	}
	return limit
}

// forEachChunk splits r into content-defined chunks and calls fn for each.
func forEachChunk(r io.Reader, c chunkCutter, fn func(chunk []byte) error) error {
	return forEachChunkBuf(r, c, make([]byte, c.max), fn)
}

// forEachChunkBuf is forEachChunk with a caller-supplied reusable buffer.
func forEachChunkBuf(r io.Reader, c chunkCutter, buf []byte, fn func(chunk []byte) error) error {
	if len(buf) < c.max {
		buf = make([]byte, c.max)
	} else {
		buf = buf[:c.max]
	}
	filled := 0
	eof := false
	for {
		for filled < c.max && !eof {
			n, err := r.Read(buf[filled:])
			filled += n
			if err == io.EOF {
				eof = true
				break
			}
			if err != nil {
				return err
			}
			if n == 0 {
				eof = true
				break
			}
		}
		if filled == 0 {
			return nil
		}
		for filled > 0 {
			cut := c.cut(buf[:filled])
			if cut < filled {
				if err := fn(buf[:cut]); err != nil {
					return err
				}
				copy(buf, buf[cut:filled])
				filled -= cut
				continue
			}
			if eof || filled == c.max {
				if err := fn(buf[:filled]); err != nil {
					return err
				}
				filled = 0
				break
			}
			break
		}
		if eof && filled == 0 {
			return nil
		}
	}
}
