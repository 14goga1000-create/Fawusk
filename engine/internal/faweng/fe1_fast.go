package faweng

import (
	"encoding/binary"
	"math/bits"
)

func fe1MatchLen(a, b []byte, maxLen int) int {
	l := 0
	for l+8 <= maxLen {
		x := binary.LittleEndian.Uint64(a[l:]) ^ binary.LittleEndian.Uint64(b[l:])
		if x != 0 {
			return l + bits.TrailingZeros64(x)/8
		}
		l += 8
	}
	for l < maxLen && a[l] == b[l] {
		l++
	}
	return l
}
