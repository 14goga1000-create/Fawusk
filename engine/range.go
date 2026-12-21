package engine

const (
	probBits = 11
	probInit = 1 << (probBits - 1)
	probMove = 5
	topValue = 1 << 24
)

type probs []uint16

func newProbs(n int) probs {
	p := make(probs, n)
	for i := range p {
		p[i] = probInit
	}
	return p
}

type rangeEncoder struct {
	low       uint64
	rng       uint32
	cache     byte
	cacheSize uint64
	out       []byte
}

func newRangeEncoder() *rangeEncoder {
	return &rangeEncoder{rng: 0xFFFFFFFF, cacheSize: 1}
}

func (e *rangeEncoder) reset(out []byte) {
	e.low = 0
	e.rng = 0xFFFFFFFF
	e.cache = 0
	e.cacheSize = 1
	e.out = out[:0]
}

func (e *rangeEncoder) shiftLow() {
	if uint32(e.low>>32) != 0 || e.low < 0xFF000000 {
		carry := byte(e.low >> 32)
		temp := e.cache
		for {
			e.out = append(e.out, temp+carry)
			temp = 0xFF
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

func (e *rangeEncoder) encodeBit(p *uint16, bit uint32) {
	bound := (e.rng >> probBits) * uint32(*p)
	if bit == 0 {
		e.rng = bound
		*p += (1<<probBits - *p) >> probMove
	} else {
		e.low += uint64(bound)
		e.rng -= bound
		*p -= *p >> probMove
	}
	if e.rng < topValue {
		e.rng <<= 8
		e.shiftLow()
	}
}

func (e *rangeEncoder) encodeDirect(bit uint32) {
	e.rng >>= 1
	if bit == 1 {
		e.low += uint64(e.rng)
	}
	if e.rng < topValue {
		e.rng <<= 8
		e.shiftLow()
	}
}

func (e *rangeEncoder) finish() []byte {
	for i := 0; i < 5; i++ {
		e.shiftLow()
	}
	return e.out
}

func encodeTree(e *rangeEncoder, p probs, bits int, sym uint32) {
	m := 1
	for i := bits - 1; i >= 0; i-- {
		bit := (sym >> uint(i)) & 1
		e.encodeBit(&p[m], bit)
		m = m<<1 | int(bit)
	}
}

type rangeDecoder struct {
	data []byte
	pos  int
	rng  uint32
	code uint32
	err  bool
}

func newRangeDecoder(data []byte) (*rangeDecoder, error) {
	if len(data) < 5 {
		return nil, ErrCorrupt
	}
	d := &rangeDecoder{data: data, rng: 0xFFFFFFFF}
	for i := 0; i < 5; i++ {
		d.code = d.code<<8 | d.readByte()
	}
	if d.err {
		return nil, ErrCorrupt
	}
	return d, nil
}

func (d *rangeDecoder) readByte() uint32 {
	if d.pos >= len(d.data) {
		d.err = true
		return 0
	}
	b := uint32(d.data[d.pos])
	d.pos++
	return b
}

func (d *rangeDecoder) normalize() {
	if d.rng < topValue {
		d.rng <<= 8
		d.code = d.code<<8 | d.readByte()
	}
}

func (d *rangeDecoder) decodeBit(p *uint16) uint32 {
	bound := (d.rng >> probBits) * uint32(*p)
	var bit uint32
	if d.code < bound {
		*p += (1<<probBits - *p) >> probMove
		d.rng = bound
	} else {
		d.code -= bound
		d.rng -= bound
		*p -= *p >> probMove
		bit = 1
	}
	d.normalize()
	return bit
}

func (d *rangeDecoder) decodeDirect() uint32 {
	d.rng >>= 1
	var bit uint32
	if d.code >= d.rng {
		d.code -= d.rng
		bit = 1
	}
	d.normalize()
	return bit
}

func decodeTree(d *rangeDecoder, p probs, bits int) (uint32, error) {
	m := 1
	for i := 0; i < bits; i++ {
		bit := d.decodeBit(&p[m])
		m = m<<1 | int(bit)
		if d.err {
			return 0, ErrCorrupt
		}
	}
	return uint32(m - (1 << bits)), nil
}
