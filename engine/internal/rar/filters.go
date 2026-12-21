package rar

import (
	"encoding/binary"
	"hash/crc32"
)

// filterE8 converts x86 CALL/JMP addresses. c selects whether only 0xE8 or
// both 0xE8 and the given byte are treated as call opcodes. In RAR5 mode the
// running offset wraps at 16 MiB.
func filterE8(c byte, v5 bool, buf []byte, offset int64) ([]byte, error) {
	const fileSize = 0x1000000
	off := int32(offset)
	for i := 0; len(buf)-i >= 5; {
		ch := buf[i]
		i++
		off++
		if ch != 0xe8 && ch != c {
			continue
		}
		if v5 {
			off %= fileSize
		}
		addr := int32(binary.LittleEndian.Uint32(buf[i:]))
		if addr < 0 {
			if addr+off >= 0 {
				binary.LittleEndian.PutUint32(buf[i:], uint32(addr+fileSize))
			}
		} else if addr < fileSize {
			binary.LittleEndian.PutUint32(buf[i:], uint32(addr-off))
		}
		off += 4
		i += 4
	}
	return buf, nil
}

// filterARM converts ARM BL instructions.
func filterARM(buf []byte, offset int64) ([]byte, error) {
	for i := 0; len(buf)-i > 3; i += 4 {
		if buf[i+3] == 0xeb {
			n := uint(buf[i]) | uint(buf[i+1])<<8 | uint(buf[i+2])<<16
			n -= (uint(offset) + uint(i)) / 4
			buf[i] = byte(n)
			buf[i+1] = byte(n >> 8)
			buf[i+2] = byte(n >> 16)
		}
	}
	return buf, nil
}

// filterDelta undoes a delta-encoded block with n interleaved channels.
func filterDelta(n int, buf []byte) ([]byte, error) {
	l := len(buf)
	out := make([]byte, l)
	pos := 0
	for ch := 0; ch < n && ch < l; ch++ {
		var c byte
		for k := ch; k < l; k += n {
			c -= buf[pos]
			pos++
			out[k] = c
		}
	}
	return out, nil
}

// v3FilterFunc is the signature of RAR3 VM-compatible filters.
type v3FilterFunc func(r map[int]uint32, global, buf []byte, offset int64) ([]byte, error)

func deltaFilterV3(r map[int]uint32, _, buf []byte, _ int64) ([]byte, error) {
	n := int(uint64(r[0]))
	if n < 0 || n > 1<<20 {
		return nil, ErrInvalidFilter
	}
	return filterDelta(n, buf)
}

func e8FilterV3(_ map[int]uint32, _, buf []byte, offset int64) ([]byte, error) {
	return filterE8(0xe8, false, buf, offset)
}

func e8e9FilterV3(_ map[int]uint32, _, buf []byte, offset int64) ([]byte, error) {
	return filterE8(0xe9, false, buf, offset)
}

// Itanium filter helpers: little-endian bit access within a 4-byte window.
var itaniumMasks = [16]byte{4, 4, 6, 6, 0, 0, 7, 7, 4, 4, 0, 0, 4, 4, 0, 0}

func getBitsLE(buf []byte, pos, count uint) uint32 {
	n := binary.LittleEndian.Uint32(buf[pos/8:])
	n >>= pos & 7
	return n & (0xFFFFFFFF >> (32 - count))
}

func setBitsLE(buf []byte, pos, count uint, bits uint32) {
	mask := (uint32(0xFFFFFFFF) >> (32 - count)) << (pos & 7)
	bits <<= pos & 7
	n := binary.LittleEndian.Uint32(buf[pos/8:])
	n = (n & ^mask) | (bits & mask)
	binary.LittleEndian.PutUint32(buf[pos/8:], n)
}

func itaniumFilterV3(_ map[int]uint32, _, buf []byte, offset int64) ([]byte, error) {
	fileOffset := uint32(offset) >> 4
	for i := 0; len(buf)-i > 21; i += 16 {
		b := buf[i:]
		c := int(b[0]&0x1f) - 0x10
		if c >= 0 {
			mask := itaniumMasks[c]
			if mask != 0 {
				for k := uint(0); k <= 2; k++ {
					if mask&(1<<k) == 0 {
						continue
					}
					pos := k*41 + 18
					if getBitsLE(b, pos+24, 4) == 5 {
						n := getBitsLE(b, pos, 20)
						n -= fileOffset
						setBitsLE(b, pos, 20, n)
					}
				}
			}
		}
		fileOffset++
	}
	return buf, nil
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func rgbFilterV3(r map[int]uint32, _, buf []byte, _ int64) ([]byte, error) {
	width := int(r[0]) - 3
	posR := int(r[1])
	l := len(buf)
	if width < 0 {
		return buf, nil
	}
	out := make([]byte, l)
	pos := 0
	for c := 0; c < 3; c++ {
		prevByte := 0
		for i := c; i < l; i += 3 {
			predicted := prevByte
			upperPos := i - width
			if width >= 0 && width <= l+3 && upperPos >= 3 {
				upperByte := int(out[upperPos])
				upperLeft := int(out[upperPos-3])
				predicted = prevByte + upperByte - upperLeft
				pa := absInt(predicted - prevByte)
				pb := absInt(predicted - upperByte)
				pc := absInt(predicted - upperLeft)
				if pa <= pb && pa <= pc {
					predicted = prevByte
				} else if pb <= pc {
					predicted = upperByte
				} else {
					predicted = upperLeft
				}
			}
			prevByte = (predicted - int(buf[pos])) & 0xFF
			out[i] = uint8(prevByte)
			pos++
		}
	}
	if posR >= 0 && posR < l {
		for i := posR; i < l-2; i += 3 {
			c := out[i+1]
			out[i] += c
			out[i+2] += c
		}
	}
	return out, nil
}

func audioFilterV3(r map[int]uint32, _, buf []byte, _ int64) ([]byte, error) {
	l := len(buf)
	chans := int(uint64(r[0]))
	if chans <= 0 {
		return nil, ErrInvalidFilter
	}
	if chans > l {
		chans = l
	}
	out := make([]byte, l)
	pos := 0
	for c := 0; c < chans; c++ {
		prevByte, byteCount := 0, 0
		var diff [7]int
		var d, k [3]int
		for i := c; i < l; i += chans {
			predicted := prevByte<<3 + k[0]*d[0] + k[1]*d[1] + k[2]*d[2]
			predicted = int(int8(predicted >> 3))
			curByte := int(int8(buf[pos]))
			pos++
			predicted -= curByte
			out[i] = uint8(predicted)

			dd := curByte << 3
			diff[0] += absInt(dd)
			diff[1] += absInt(dd - d[0])
			diff[2] += absInt(dd + d[0])
			diff[3] += absInt(dd - d[1])
			diff[4] += absInt(dd + d[1])
			diff[5] += absInt(dd - d[2])
			diff[6] += absInt(dd + d[2])

			prevDelta := int(int8(predicted - prevByte))
			prevByte = predicted
			d[2] = d[1]
			d[1] = prevDelta - d[0]
			d[0] = prevDelta

			if byteCount&0x1f == 0 {
				minDiff := diff[0]
				diff[0] = 0
				n := 0
				for j := 1; j < len(diff); j++ {
					if diff[j] < minDiff {
						minDiff = diff[j]
						n = j
					}
					diff[j] = 0
				}
				n--
				if n >= 0 {
					m := n / 2
					if n%2 == 0 {
						if k[m] >= -16 {
							k[m]--
						}
					} else if k[m] < 16 {
						k[m]++
					}
				}
			}
			byteCount++
		}
	}
	return out, nil
}

// lookupV3Filter returns the built-in filter matching a RAR3 VM program, or
// ErrUnsupported when the program would need the full VM interpreter.
func lookupV3Filter(code []byte) (v3FilterFunc, error) {
	if len(code) == 0 {
		return nil, ErrInvalidFilter
	}
	sum := crc32.ChecksumIEEE(code)
	switch {
	case sum == 0xad576887 && len(code) == 53:
		return e8FilterV3, nil
	case sum == 0x3cd7e57e && len(code) == 57:
		return e8e9FilterV3, nil
	case sum == 0x3769893f && len(code) == 120:
		return itaniumFilterV3, nil
	case sum == 0x0e06077d && len(code) == 29:
		return deltaFilterV3, nil
	case sum == 0x1c2c5dc8 && len(code) == 149:
		return rgbFilterV3, nil
	case sum == 0xbc85e701 && len(code) == 216:
		return audioFilterV3, nil
	}
	return nil, unsupportedErr("RAR3 custom filter VM")
}
