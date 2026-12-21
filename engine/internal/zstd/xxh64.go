package zstd

import (
	"encoding/binary"
	"math/bits"
)

// XXH64 implementation (streaming + one-shot), written from the public
// algorithm description.  Zstandard content checksums use the low 32 bits of
// XXH64(data, 0).

const (
	xxhPrime1 uint64 = 11400714785074694791
	xxhPrime2 uint64 = 14029467366897019727
	xxhPrime3 uint64 = 1609587929392839161
	xxhPrime4 uint64 = 9650029242287828579
	xxhPrime5 uint64 = 2870177450012600261
)

type xxh64State struct {
	v1, v2, v3, v4 uint64
	seed           uint64
	total          uint64
	buf            [32]byte
	bufLen         int
}

func (s *xxh64State) reset() {
	s.seed = 0
	s.v1 = xxhPrime1
	s.v1 += xxhPrime2
	s.v2 = xxhPrime2
	s.v3 = 0
	s.v4 = 0
	s.v4 -= xxhPrime1
	s.total = 0
	s.bufLen = 0
}

func xxhRound(acc, input uint64) uint64 {
	acc += input * xxhPrime2
	acc = bits.RotateLeft64(acc, 31)
	acc *= xxhPrime1
	return acc
}

func xxhMergeRound(acc, val uint64) uint64 {
	val = xxhRound(0, val)
	acc ^= val
	acc = acc*xxhPrime1 + xxhPrime4
	return acc
}

func (s *xxh64State) update(p []byte) {
	if len(p) == 0 {
		return
	}
	s.total += uint64(len(p))
	if s.bufLen > 0 {
		n := copy(s.buf[s.bufLen:], p)
		s.bufLen += n
		p = p[n:]
		if s.bufLen == 32 {
			s.v1 = xxhRound(s.v1, binary.LittleEndian.Uint64(s.buf[0:8]))
			s.v2 = xxhRound(s.v2, binary.LittleEndian.Uint64(s.buf[8:16]))
			s.v3 = xxhRound(s.v3, binary.LittleEndian.Uint64(s.buf[16:24]))
			s.v4 = xxhRound(s.v4, binary.LittleEndian.Uint64(s.buf[24:32]))
			s.bufLen = 0
		}
	}
	for len(p) >= 32 {
		s.v1 = xxhRound(s.v1, binary.LittleEndian.Uint64(p[0:8]))
		s.v2 = xxhRound(s.v2, binary.LittleEndian.Uint64(p[8:16]))
		s.v3 = xxhRound(s.v3, binary.LittleEndian.Uint64(p[16:24]))
		s.v4 = xxhRound(s.v4, binary.LittleEndian.Uint64(p[24:32]))
		p = p[32:]
	}
	if len(p) > 0 {
		copy(s.buf[:], p)
		s.bufLen = len(p)
	}
}

func (s *xxh64State) digest() uint64 {
	var h uint64
	if s.total >= 32 {
		h = bits.RotateLeft64(s.v1, 1) + bits.RotateLeft64(s.v2, 7) +
			bits.RotateLeft64(s.v3, 12) + bits.RotateLeft64(s.v4, 18)
		h = xxhMergeRound(h, s.v1)
		h = xxhMergeRound(h, s.v2)
		h = xxhMergeRound(h, s.v3)
		h = xxhMergeRound(h, s.v4)
	} else {
		h = s.seed + xxhPrime5
	}
	h += s.total
	p := s.buf[:s.bufLen]
	for len(p) >= 8 {
		k := xxhRound(0, binary.LittleEndian.Uint64(p[:8]))
		h ^= k
		h = bits.RotateLeft64(h, 27)*xxhPrime1 + xxhPrime4
		p = p[8:]
	}
	if len(p) >= 4 {
		h ^= uint64(binary.LittleEndian.Uint32(p[:4])) * xxhPrime1
		h = bits.RotateLeft64(h, 23)*xxhPrime2 + xxhPrime3
		p = p[4:]
	}
	for _, b := range p {
		h ^= uint64(b) * xxhPrime5
		h = bits.RotateLeft64(h, 11) * xxhPrime1
	}
	h ^= h >> 33
	h *= xxhPrime2
	h ^= h >> 29
	h *= xxhPrime3
	h ^= h >> 32
	return h
}

func xxh64Sum(p []byte) uint64 {
	var s xxh64State
	s.reset()
	s.update(p)
	return s.digest()
}
