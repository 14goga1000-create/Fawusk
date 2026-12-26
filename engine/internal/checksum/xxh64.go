package checksum

// XXH64 primes and size constants.
const (
	xxhPrime1 uint64 = 11400714785074694791
	xxhPrime2 uint64 = 14029467366897019727
	xxhPrime3 uint64 = 1609587929392839161
	xxhPrime4 uint64 = 9650029242287828579
	xxhPrime5 uint64 = 2870177450012600261

	// XXH64Size is the size of an XXH64 digest in bytes.
	XXH64Size = 8
	// XXH64BlockSize is the internal stripe size of XXH64 in bytes.
	XXH64BlockSize = 32
)

// XXH64State is a streaming XXH64 state. Its zero value is not ready for use;
// obtain one from NewXXH64.
type XXH64State struct {
	v1, v2, v3, v4 uint64
	seed           uint64
	total          uint64
	mem            [XXH64BlockSize]byte
	memsize        int
}

func xxhRound(acc, input uint64) uint64 {
	acc += input * xxhPrime2
	acc = acc<<31 | acc>>33
	acc *= xxhPrime1
	return acc
}

func xxhMergeRound(acc, val uint64) uint64 {
	val = xxhRound(0, val)
	acc ^= val
	acc = acc*xxhPrime1 + xxhPrime4
	return acc
}

func xxhAvalanche(h uint64) uint64 {
	h ^= h >> 33
	h *= xxhPrime2
	h ^= h >> 29
	h *= xxhPrime3
	h ^= h >> 32
	return h
}

// NewXXH64 returns a streaming XXH64 state initialized with seed.
func NewXXH64(seed uint64) *XXH64State {
	h := new(XXH64State)
	h.init(seed)
	return h
}

func (h *XXH64State) init(seed uint64) {
	h.seed = seed
	h.v1 = seed + xxhPrime1 + xxhPrime2
	h.v2 = seed + xxhPrime2
	h.v3 = seed
	h.v4 = seed - xxhPrime1
	h.total = 0
	h.memsize = 0
}

// Reset restores the state to the initial value for its seed.
func (h *XXH64State) Reset() {
	h.init(h.seed)
}

// Size returns the digest size in bytes (8).
func (h *XXH64State) Size() int { return XXH64Size }

// BlockSize returns the internal stripe size in bytes (32).
func (h *XXH64State) BlockSize() int { return XXH64BlockSize }

// Write absorbs p into the running state. It always returns len(p), nil.
func (h *XXH64State) Write(p []byte) (int, error) {
	nn := len(p)
	h.total += uint64(nn)
	if h.memsize+len(p) < XXH64BlockSize {
		h.memsize += copy(h.mem[h.memsize:], p)
		return nn, nil
	}
	if h.memsize > 0 {
		n := copy(h.mem[h.memsize:], p)
		h.updateStripe(h.mem[:])
		p = p[n:]
		h.memsize = 0
	}
	for len(p) >= XXH64BlockSize {
		h.updateStripe(p[:XXH64BlockSize])
		p = p[XXH64BlockSize:]
	}
	if len(p) > 0 {
		h.memsize = copy(h.mem[:], p)
	}
	return nn, nil
}

func (h *XXH64State) updateStripe(p []byte) {
	_ = p[31]
	h.v1 = xxhRound(h.v1, uint64(p[0])|uint64(p[1])<<8|uint64(p[2])<<16|uint64(p[3])<<24|
		uint64(p[4])<<32|uint64(p[5])<<40|uint64(p[6])<<48|uint64(p[7])<<56)
	h.v2 = xxhRound(h.v2, uint64(p[8])|uint64(p[9])<<8|uint64(p[10])<<16|uint64(p[11])<<24|
		uint64(p[12])<<32|uint64(p[13])<<40|uint64(p[14])<<48|uint64(p[15])<<56)
	h.v3 = xxhRound(h.v3, uint64(p[16])|uint64(p[17])<<8|uint64(p[18])<<16|uint64(p[19])<<24|
		uint64(p[20])<<32|uint64(p[21])<<40|uint64(p[22])<<48|uint64(p[23])<<56)
	h.v4 = xxhRound(h.v4, uint64(p[24])|uint64(p[25])<<8|uint64(p[26])<<16|uint64(p[27])<<24|
		uint64(p[28])<<32|uint64(p[29])<<40|uint64(p[30])<<48|uint64(p[31])<<56)
}

// Sum64 returns the 64-bit XXH64 digest without changing the state.
func (h *XXH64State) Sum64() uint64 {
	var digest uint64
	if h.total >= XXH64BlockSize {
		digest = (h.v1<<1 | h.v1>>63) +
			(h.v2<<7 | h.v2>>57) +
			(h.v3<<12 | h.v3>>52) +
			(h.v4<<18 | h.v4>>46)
		digest = xxhMergeRound(digest, h.v1)
		digest = xxhMergeRound(digest, h.v2)
		digest = xxhMergeRound(digest, h.v3)
		digest = xxhMergeRound(digest, h.v4)
	} else {
		digest = h.seed + xxhPrime5
	}
	digest += h.total
	return xxhFinalize(digest, h.mem[:h.memsize])
}

// Sum appends the current digest to b in big-endian order and returns the
// extended slice. It does not change the state.
func (h *XXH64State) Sum(b []byte) []byte {
	v := h.Sum64()
	return append(b, byte(v>>56), byte(v>>48), byte(v>>40), byte(v>>32), byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

// xxhFinalize consumes the remaining 0..31 buffered bytes and avalanches.
func xxhFinalize(h uint64, p []byte) uint64 {
	for len(p) >= 8 {
		k1 := uint64(p[0]) | uint64(p[1])<<8 | uint64(p[2])<<16 | uint64(p[3])<<24 |
			uint64(p[4])<<32 | uint64(p[5])<<40 | uint64(p[6])<<48 | uint64(p[7])<<56
		k1 = xxhRound(0, k1)
		h ^= k1
		h = (h<<27|h>>37)*xxhPrime1 + xxhPrime4
		p = p[8:]
	}
	if len(p) >= 4 {
		h ^= (uint64(p[0]) | uint64(p[1])<<8 | uint64(p[2])<<16 | uint64(p[3])<<24) * xxhPrime1
		h = (h<<23|h>>41)*xxhPrime2 + xxhPrime3
		p = p[4:]
	}
	for _, v := range p {
		h ^= uint64(v) * xxhPrime5
		h = (h<<11 | h>>53) * xxhPrime1
	}
	return xxhAvalanche(h)
}

// XXH64 returns the XXH64 hash of data with the given seed.
func XXH64(data []byte, seed uint64) uint64 {
	var h XXH64State
	h.init(seed)
	h.Write(data)
	return h.Sum64()
}
