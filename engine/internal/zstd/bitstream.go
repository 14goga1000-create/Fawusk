package zstd

import (
	"encoding/binary"
	"engine/v2/internal/errfmt"
	"errors"
	"io"
)

var (
	errCorrupt     = errors.New("zstd: corrupt input")
	errTruncated   = errfmt.Errorf("zstd: truncated input: %w", io.ErrUnexpectedEOF)
	errClosed      = errors.New("zstd: decoder is closed")
	errWriterClose = errors.New("zstd: encoder is closed")
)

func corruptf(format string, args ...any) error {
	return errfmt.Errorf("%w: %s", errCorrupt, errfmt.Sprintf(format, args...))
}

// revBitReader reads a zstd backward bitstream (Huffman streams, FSE streams).
// The stream occupies bits [0, bitPos) of data (little-endian bit numbering:
// bit p is data[p/8] bit p%8).  Bits are consumed from bitPos-1 downwards; a
// field of n bits read from the stream has its least significant bit at the
// lowest position, so fields are accumulated MSB-first in reading order.
type revBitReader struct {
	data   []byte
	bitPos int
}

// newRevBitReader locates the sentinel bit (highest set bit of the last byte)
// and positions the reader just below it.
func newRevBitReader(data []byte) (revBitReader, error) {
	if len(data) == 0 {
		return revBitReader{}, corruptf("empty bitstream")
	}
	last := data[len(data)-1]
	if last == 0 {
		return revBitReader{}, corruptf("bitstream's last byte is zero")
	}
	hb := 7
	for last&(1<<uint(hb)) == 0 {
		hb--
	}
	return revBitReader{data: data, bitPos: (len(data)-1)*8 + hb}, nil
}

// extract returns n bits starting at absolute bit offset start as an integer
// (bit start is the least significant bit).  n must be <= 56 and
// start+n <= 8*len(data).
func (r *revBitReader) extract(start, n int) uint64 {
	if n <= 0 {
		return 0
	}
	byteIdx := start >> 3
	shift := uint(start & 7)
	d := r.data[byteIdx:]
	var v uint64
	if len(d) >= 8 {
		v = binary.LittleEndian.Uint64(d)
	} else {
		for i := len(d) - 1; i >= 0; i-- {
			v |= uint64(d[i]) << (8 * uint(i))
		}
	}
	v >>= shift
	if n < 64 {
		v &= (uint64(1) << uint(n)) - 1
	}
	return v
}

// read consumes n bits (0..31).  It reports false if fewer than n bits remain.
func (r *revBitReader) read(n uint8) (uint32, bool) {
	if n == 0 {
		return 0, true
	}
	if int(n) > r.bitPos {
		return 0, false
	}
	start := r.bitPos - int(n)
	v := r.extract(start, int(n))
	r.bitPos = start
	return uint32(v), true
}

// readPad consumes n bits; if fewer than n bits remain the missing low bits
// are treated as zero and overflow is reported.
func (r *revBitReader) readPad(n uint8) (uint32, bool) {
	if n == 0 {
		return 0, false
	}
	if int(n) <= r.bitPos {
		v, _ := r.read(n)
		return v, false
	}
	var v uint64
	if r.bitPos > 0 {
		v = r.extract(0, r.bitPos)
	}
	r.bitPos = 0
	return uint32(v), true
}

// peek returns the next n bits (MSB-first) without consuming them; missing
// low bits are zero-padded.
func (r *revBitReader) peek(n int) uint64 {
	if n <= 0 {
		return 0
	}
	if r.bitPos >= n {
		return r.extract(r.bitPos-n, n)
	}
	if r.bitPos <= 0 {
		return 0
	}
	v := r.extract(0, r.bitPos)
	return v << uint(n-r.bitPos)
}

// fwdBitReader reads a forward bitstream (FSE table descriptions), LSB-first.
type fwdBitReader struct {
	data   []byte
	bitPos int
}

// peek returns the next n bits (n <= 32) as a little-endian value without
// consuming them.  ok is false if fewer than n bits remain.
func (r *fwdBitReader) peek(n int) (uint32, bool) {
	if n == 0 {
		return 0, true
	}
	if n < 0 || n > 32 || r.bitPos+n > len(r.data)*8 {
		return 0, false
	}
	byteIdx := r.bitPos >> 3
	shift := uint(r.bitPos & 7)
	d := r.data[byteIdx:]
	var v uint64
	if len(d) >= 8 {
		v = binary.LittleEndian.Uint64(d)
	} else {
		for i := len(d) - 1; i >= 0; i-- {
			v |= uint64(d[i]) << (8 * uint(i))
		}
	}
	v >>= shift
	return uint32(v & ((uint64(1) << uint(n)) - 1)), true
}

func (r *fwdBitReader) consume(n int) { r.bitPos += n }

// bitWriter writes bits forward into a little-endian bit stream (the format
// zstd bitstreams are written in before they are read backwards).
type bitWriter struct {
	out []byte
	buf uint64
	n   uint
}

func (w *bitWriter) reset(out []byte) {
	w.out = out[:0]
	w.buf = 0
	w.n = 0
}

// add writes the n low bits of value, least significant bit first.
// n must be <= 32.
func (w *bitWriter) add(value uint32, n uint) {
	if n == 0 {
		return
	}
	if n < 32 {
		value &= (1 << n) - 1
	}
	w.buf |= uint64(value) << w.n
	w.n += n
	for w.n >= 8 {
		w.out = append(w.out, byte(w.buf))
		w.buf >>= 8
		w.n -= 8
	}
}

// close appends the sentinel 1 bit and flushes the last partial byte.
func (w *bitWriter) close() []byte {
	w.add(1, 1)
	if w.n > 0 {
		w.out = append(w.out, byte(w.buf))
		w.buf = 0
		w.n = 0
	}
	return w.out
}

func nextPow2(v uint64) uint64 {
	if v <= 1 {
		return 1
	}
	v--
	v |= v >> 1
	v |= v >> 2
	v |= v >> 4
	v |= v >> 8
	v |= v >> 16
	v |= v >> 32
	v++
	return v
}
