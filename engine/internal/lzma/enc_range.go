package lzma

// rangeEncoder implements the LZMA range encoder (mirror of rangeDecoder).
type rangeEncoder struct {
	buf       []byte
	low       uint64
	rng       uint32
	cache     byte
	cacheSize uint64
}

func (e *rangeEncoder) init() {
	e.buf = e.buf[:0]
	e.low = 0
	e.rng = 0xFFFFFFFF
	e.cache = 0
	e.cacheSize = 1
}

func (e *rangeEncoder) shiftLow() {
	if uint32(e.low) < 0xFF000000 || uint32(e.low>>32) != 0 {
		tmp := e.cache
		for {
			e.buf = append(e.buf, tmp+byte(e.low>>32))
			tmp = 0xFF
			e.cacheSize--
			if e.cacheSize == 0 {
				break
			}
		}
		e.cache = byte(e.low >> 24)
	}
	e.cacheSize++
	e.low = uint64(uint32(e.low) << 8)
}

func (e *rangeEncoder) encodeBit(prob *uint16, bit uint32) {
	bound := (e.rng >> 11) * uint32(*prob)
	if bit == 0 {
		e.rng = bound
		*prob += (kBitModelTotal - *prob) >> kMoveBits
	} else {
		e.low += uint64(bound)
		e.rng -= bound
		*prob -= *prob >> kMoveBits
	}
	if e.rng < kTopValue {
		e.rng <<= 8
		e.shiftLow()
	}
}

func (e *rangeEncoder) directBits(v uint32, n uint32) {
	for i := int(n) - 1; i >= 0; i-- {
		e.rng >>= 1
		if (v>>uint(i))&1 != 0 {
			e.low += uint64(e.rng)
		}
		if e.rng < kTopValue {
			e.rng <<= 8
			e.shiftLow()
		}
	}
}

func (e *rangeEncoder) bitTree(probs []uint16, bits uint32, sym uint32) {
	m := uint32(1)
	for i := int(bits) - 1; i >= 0; i-- {
		bit := (sym >> uint(i)) & 1
		e.encodeBit(&probs[m], bit)
		m = m<<1 | bit
	}
}

func (e *rangeEncoder) revBitTree(probs []uint16, bits uint32, sym uint32) {
	m := uint32(1)
	for i := uint32(0); i < bits; i++ {
		bit := (sym >> i) & 1
		e.encodeBit(&probs[m], bit)
		m = m<<1 | bit
	}
}

func (e *rangeEncoder) flush() {
	for i := 0; i < 5; i++ {
		e.shiftLow()
	}
}
