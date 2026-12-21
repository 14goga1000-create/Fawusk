package sevenzip

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// LZMA constants (see the LZMA specification).
const (
	lzmaNumStates        = 12
	lzmaNumPosStatesMax  = 16
	lzmaNumLenToPosState = 4
	lzmaNumAlignBits     = 4
	lzmaEndPosModel      = 14
	lzmaNumFullDistances = 1 << (lzmaEndPosModel / 2)
	lzmaNumPosDecoders   = lzmaNumFullDistances - lzmaEndPosModel

	probBits      = 11
	probTotal     = 1 << probBits
	probInit      = probTotal >> 1
	probMoveBits  = 5
	rangeTopValue = 1 << 24
)

var errLZMAEndMarker = errors.New("sevenzip: lzma end marker")

// rangeDecoder is the binary range decoder used by LZMA, LZMA2 and BCJ2.
type rangeDecoder struct {
	data []byte
	pos  int
	rng  uint32
	code uint32
	err  error
}

func (rd *rangeDecoder) init(data []byte) error {
	if len(data) < 5 {
		return fmt.Errorf("%w: LZMA range coder stream too short", ErrCorrupt)
	}
	if data[0] != 0 {
		return fmt.Errorf("%w: invalid LZMA range coder start byte", ErrCorrupt)
	}
	rd.data = data
	rd.pos = 5
	rd.rng = 0xFFFFFFFF
	rd.code = binary.BigEndian.Uint32(data[1:5])
	rd.err = nil
	return nil
}

func (rd *rangeDecoder) normalize() {
	if rd.rng < rangeTopValue {
		if rd.pos >= len(rd.data) {
			rd.err = io.ErrUnexpectedEOF
			// Keep the range in a safe state so arithmetic cannot underflow
			// while the caller unwinds and reports the error.
			rd.rng = rangeTopValue
			return
		}
		rd.rng <<= 8
		rd.code = rd.code<<8 | uint32(rd.data[rd.pos])
		rd.pos++
	}
}

func (rd *rangeDecoder) bit(p *uint16) uint32 {
	rd.normalize()
	ttt := uint32(*p)
	bound := (rd.rng >> probBits) * ttt
	if rd.code < bound {
		rd.rng = bound
		*p = uint16(ttt + ((probTotal - ttt) >> probMoveBits))
		return 0
	}
	rd.rng -= bound
	rd.code -= bound
	*p = uint16(ttt - (ttt >> probMoveBits))
	return 1
}

func (rd *rangeDecoder) directBits(n int) uint32 {
	var res uint32
	for i := 0; i < n; i++ {
		rd.normalize()
		rd.rng >>= 1
		res <<= 1
		if rd.code >= rd.rng {
			rd.code -= rd.rng
			res |= 1
		}
	}
	return res
}

// bitTree decodes nbits using a normal (MSB first) bit tree. probs[base+1] is
// the root of the tree.
func (rd *rangeDecoder) bitTree(probs []uint16, base, nbits int) uint32 {
	m := 1
	for i := 0; i < nbits; i++ {
		m = (m << 1) | int(rd.bit(&probs[base+m]))
	}
	return uint32(m - (1 << nbits))
}

// bitTreeRev decodes nbits using a reverse (LSB first) bit tree.
func (rd *rangeDecoder) bitTreeRev(probs []uint16, base, nbits int) uint32 {
	m := 1
	var sym uint32
	for i := 0; i < nbits; i++ {
		b := rd.bit(&probs[base+m])
		m = (m << 1) | int(b)
		sym |= b << uint(i)
	}
	return sym
}

// lzmaProbs holds all adaptive probability models of an LZMA decoder.
type lzmaProbs struct {
	isMatch     [lzmaNumStates * lzmaNumPosStatesMax]uint16
	isRep       [lzmaNumStates]uint16
	isRepG0     [lzmaNumStates]uint16
	isRepG1     [lzmaNumStates]uint16
	isRepG2     [lzmaNumStates]uint16
	isRep0Long  [lzmaNumStates * lzmaNumPosStatesMax]uint16
	posSlot     [lzmaNumLenToPosState * 64]uint16
	posDecoders [lzmaNumPosDecoders]uint16
	posAlign    [1 << lzmaNumAlignBits]uint16

	lenChoice  uint16
	lenChoice2 uint16
	lenLow     [lzmaNumPosStatesMax * 8]uint16
	lenMid     [lzmaNumPosStatesMax * 8]uint16
	lenHigh    [256]uint16

	repLenChoice  uint16
	repLenChoice2 uint16
	repLenLow     [lzmaNumPosStatesMax * 8]uint16
	repLenMid     [lzmaNumPosStatesMax * 8]uint16
	repLenHigh    [256]uint16

	lit []uint16
}

func fillProbs(s []uint16) {
	for i := range s {
		s[i] = probInit
	}
}

func (p *lzmaProbs) reset() {
	fillProbs(p.isMatch[:])
	fillProbs(p.isRep[:])
	fillProbs(p.isRepG0[:])
	fillProbs(p.isRepG1[:])
	fillProbs(p.isRepG2[:])
	fillProbs(p.isRep0Long[:])
	fillProbs(p.posSlot[:])
	fillProbs(p.posDecoders[:])
	fillProbs(p.posAlign[:])
	p.lenChoice, p.lenChoice2 = probInit, probInit
	fillProbs(p.lenLow[:])
	fillProbs(p.lenMid[:])
	fillProbs(p.lenHigh[:])
	p.repLenChoice, p.repLenChoice2 = probInit, probInit
	fillProbs(p.repLenLow[:])
	fillProbs(p.repLenMid[:])
	fillProbs(p.repLenHigh[:])
	fillProbs(p.lit)
}

// ringBuffer is the LZMA dictionary window. Its logical size is
// min(dictionarySize, outSize). The backing slice grows lazily so truncated
// or corrupt streams do not cause a large up-front allocation.
type ringBuffer struct {
	buf   []byte
	limit uint32
	pos   uint32
	total uint64
}

func newRingBuffer(dictSize, outSize uint64) *ringBuffer {
	lim := dictSize
	if outSize < lim {
		lim = outSize
	}
	if lim == 0 {
		lim = 1
	}
	if lim > 0xFFFFFFFF {
		lim = 0xFFFFFFFF
	}
	initLen := lim
	if initLen > 1<<16 {
		initLen = 1 << 16
	}
	return &ringBuffer{buf: make([]byte, initLen), limit: uint32(lim)}
}

// reset starts a new dictionary (LZMA2 dictionary reset).
func (r *ringBuffer) reset() {
	r.pos = 0
	r.total = 0
}

func (r *ringBuffer) put(b byte) {
	if int(r.pos) == len(r.buf) {
		if uint64(len(r.buf)) < uint64(r.limit) {
			nl := len(r.buf) * 2
			if uint64(nl) > uint64(r.limit) {
				nl = int(r.limit)
			}
			nb := make([]byte, nl)
			copy(nb, r.buf)
			r.buf = nb
		} else {
			r.pos = 0
		}
	}
	r.buf[r.pos] = b
	r.pos++
	r.total++
}

// get returns the byte dist positions before the next write position. dist
// must be 1..min(limit,total) and the caller is responsible for validation.
func (r *ringBuffer) get(dist uint32) byte {
	if r.pos >= dist {
		return r.buf[r.pos-dist]
	}
	return r.buf[uint32(len(r.buf))-(dist-r.pos)]
}

type lzmaCore struct {
	lc, lp, pb uint
	probs      lzmaProbs
	state      uint32
	rep        [4]uint32
	ring       *ringBuffer
	out        []byte
	outSize    uint64
}

func newLzmaCore(lc, lp, pb uint, dictSize, outSize uint64) *lzmaCore {
	initialCap := outSize
	if initialCap > 1<<16 {
		initialCap = 1 << 16
	}
	c := &lzmaCore{
		ring:    newRingBuffer(dictSize, outSize),
		out:     make([]byte, 0, int(initialCap)),
		outSize: outSize,
	}
	c.setProps(lc, lp, pb)
	return c
}

// setProps installs new lc/lp/pb values and resets the LZMA state, match
// repetitions and probability models.
func (c *lzmaCore) setProps(lc, lp, pb uint) {
	c.lc, c.lp, c.pb = lc, lp, pb
	n := 0x300 << (lc + lp)
	if len(c.probs.lit) != n {
		c.probs.lit = make([]uint16, n)
	}
	c.probs.reset()
	c.state = 0
	c.rep = [4]uint32{}
}

func lzmaCorrupt(err error) error {
	return fmt.Errorf("%w: LZMA stream truncated or corrupt (%v)", ErrCorrupt, err)
}

func lzmaOverrun() error {
	return fmt.Errorf("%w: LZMA stream overruns declared size", ErrCorrupt)
}

// decodeLen decodes a match length minus 2.
func (c *lzmaCore) decodeLen(rd *rangeDecoder, rep bool, posState uint32) uint32 {
	p := &c.probs
	choice, choice2 := &p.lenChoice, &p.lenChoice2
	low, mid, high := p.lenLow[:], p.lenMid[:], p.lenHigh[:]
	if rep {
		choice, choice2 = &p.repLenChoice, &p.repLenChoice2
		low, mid, high = p.repLenLow[:], p.repLenMid[:], p.repLenHigh[:]
	}
	base := int(posState) * 8
	if rd.bit(choice) == 0 {
		return 2 + rd.bitTree(low, base, 3)
	}
	if rd.bit(choice2) == 0 {
		return 2 + 8 + rd.bitTree(mid, base, 3)
	}
	return 2 + 16 + rd.bitTree(high, 0, 8)
}

func (c *lzmaCore) copyMatch(n uint32, target uint64) error {
	dist := uint64(c.rep[0]) + 1
	if dist > c.ring.total || dist > uint64(c.ring.limit) {
		return fmt.Errorf("%w: invalid LZMA match distance %d (available %d)", ErrCorrupt, dist, c.ring.total)
	}
	if uint64(len(c.out))+uint64(n) > target {
		return lzmaOverrun()
	}
	d := uint32(dist)
	for i := uint32(0); i < n; i++ {
		b := c.ring.get(d)
		c.ring.put(b)
		c.out = append(c.out, b)
	}
	return nil
}

// decode produces exactly want bytes and appends them to c.out. If allowEnd
// is true a valid LZMA end marker terminates decoding with errLZMAEndMarker.
func (c *lzmaCore) decode(rd *rangeDecoder, want uint64, allowEnd bool) error {
	target := uint64(len(c.out)) + want
	if target < uint64(len(c.out)) || target > c.outSize {
		return lzmaOverrun()
	}
	probs := &c.probs
	pbMask := uint32(1<<c.pb - 1)
	lpMask := uint32(1<<c.lp - 1)
	for uint64(len(c.out)) < target {
		if rd.err != nil {
			return lzmaCorrupt(rd.err)
		}
		total := c.ring.total
		posState := uint32(total) & pbMask
		st := c.state

		if rd.bit(&probs.isMatch[int(st)*lzmaNumPosStatesMax+int(posState)]) == 0 {
			// Literal byte.
			var prev byte
			if total > 0 {
				prev = c.ring.get(1)
			}
			litCtx := ((uint32(total) & lpMask) << c.lc) + (uint32(prev) >> (8 - c.lc))
			base := int(litCtx) * 0x300
			sym := uint32(1)
			if st >= 7 {
				if uint64(c.rep[0])+1 > total || c.rep[0]+1 > c.ring.limit {
					return fmt.Errorf("%w: invalid LZMA literal match distance", ErrCorrupt)
				}
				matchByte := c.ring.get(c.rep[0] + 1)
				for sym < 0x100 {
					matchBit := uint32(matchByte >> 7)
					matchByte <<= 1
					bit := rd.bit(&probs.lit[base+((1+int(matchBit))<<8)+int(sym)])
					sym = (sym << 1) | bit
					if matchBit != bit {
						for sym < 0x100 {
							sym = (sym << 1) | rd.bit(&probs.lit[base+int(sym)])
						}
						break
					}
				}
			} else {
				for sym < 0x100 {
					sym = (sym << 1) | rd.bit(&probs.lit[base+int(sym)])
				}
			}
			if rd.err != nil {
				return lzmaCorrupt(rd.err)
			}
			b := byte(sym)
			c.ring.put(b)
			c.out = append(c.out, b)
			if st < 4 {
				c.state = 0
			} else if st < 10 {
				c.state = st - 3
			} else {
				c.state = st - 6
			}
			continue
		}

		if rd.bit(&probs.isRep[st]) == 0 {
			// New match: decode length and distance.
			c.rep[3], c.rep[2], c.rep[1] = c.rep[2], c.rep[1], c.rep[0]
			matchLen := c.decodeLen(rd, false, posState)
			if rd.err != nil {
				return lzmaCorrupt(rd.err)
			}
			ltps := matchLen - 2
			if ltps > lzmaNumLenToPosState-1 {
				ltps = lzmaNumLenToPosState - 1
			}
			posSlot := rd.bitTree(probs.posSlot[:], int(ltps)*64, 6)
			var rep0 uint32
			if posSlot < 4 {
				rep0 = posSlot
			} else {
				numDirect := (posSlot >> 1) - 1
				rep0 = (2 | (posSlot & 1)) << numDirect
				if posSlot < lzmaEndPosModel {
					rep0 += rd.bitTreeRev(probs.posDecoders[:], int(rep0)-int(posSlot)-1, int(numDirect))
				} else {
					rep0 += rd.directBits(int(numDirect)-lzmaNumAlignBits) << lzmaNumAlignBits
					rep0 += rd.bitTreeRev(probs.posAlign[:], 0, lzmaNumAlignBits)
				}
			}
			if rd.err != nil {
				return lzmaCorrupt(rd.err)
			}
			if rep0 == 0xFFFFFFFF {
				if allowEnd {
					return errLZMAEndMarker
				}
				return fmt.Errorf("%w: unexpected LZMA end marker", ErrCorrupt)
			}
			c.rep[0] = rep0
			if st < 7 {
				c.state = 7
			} else {
				c.state = 10
			}
			if err := c.copyMatch(matchLen, target); err != nil {
				return err
			}
			continue
		}

		// Repeated match: reuse one of the last four distances.
		var matchLen uint32
		if rd.bit(&probs.isRepG0[st]) == 0 {
			if rd.bit(&probs.isRep0Long[int(st)*lzmaNumPosStatesMax+int(posState)]) == 0 {
				// Short rep: a single byte at distance rep0.
				if st < 7 {
					c.state = 9
				} else {
					c.state = 11
				}
				if rd.err != nil {
					return lzmaCorrupt(rd.err)
				}
				if err := c.copyMatch(1, target); err != nil {
					return err
				}
				continue
			}
		} else {
			var dist uint32
			if rd.bit(&probs.isRepG1[st]) == 0 {
				dist = c.rep[1]
			} else {
				if rd.bit(&probs.isRepG2[st]) == 0 {
					dist = c.rep[2]
				} else {
					dist = c.rep[3]
					c.rep[3] = c.rep[2]
				}
				c.rep[2] = c.rep[1]
			}
			c.rep[1] = c.rep[0]
			c.rep[0] = dist
		}
		matchLen = c.decodeLen(rd, true, posState)
		if st < 7 {
			c.state = 8
		} else {
			c.state = 11
		}
		if rd.err != nil {
			return lzmaCorrupt(rd.err)
		}
		if err := c.copyMatch(matchLen, target); err != nil {
			return err
		}
	}
	if rd.err != nil {
		return lzmaCorrupt(rd.err)
	}
	return nil
}

// decodeLZMA decodes a raw LZMA1 stream with 5-byte properties.
func decodeLZMA(props, in []byte, outSize uint64) ([]byte, error) {
	if len(props) != 5 {
		return nil, fmt.Errorf("%w: LZMA coder needs 5 property bytes, got %d", ErrCorrupt, len(props))
	}
	if outSize > maxFolderSize {
		return nil, fmt.Errorf("%w: LZMA output too large", ErrCorrupt)
	}
	prop := props[0]
	if prop >= 9*5*5 {
		return nil, fmt.Errorf("%w: invalid LZMA properties byte", ErrCorrupt)
	}
	lc := uint(prop % 9)
	lp := uint((prop / 9) % 5)
	pb := uint(prop / 45)
	dictSize := uint64(binary.LittleEndian.Uint32(props[1:5]))
	if dictSize == 0 {
		return nil, fmt.Errorf("%w: invalid LZMA dictionary size", ErrCorrupt)
	}
	if outSize == 0 {
		return []byte{}, nil
	}
	core := newLzmaCore(lc, lp, pb, dictSize, outSize)
	rd := &rangeDecoder{}
	if err := rd.init(in); err != nil {
		return nil, err
	}
	err := core.decode(rd, outSize, true)
	if err != nil && !errors.Is(err, errLZMAEndMarker) {
		return nil, err
	}
	if uint64(len(core.out)) != outSize {
		return nil, fmt.Errorf("%w: LZMA stream ended early at %d of %d bytes", ErrCorrupt, len(core.out), outSize)
	}
	return core.out, nil
}

// decodeLZMA2 decodes an LZMA2 stream. props is the single dictionary size
// byte; each LZMA chunk carries its own lc/lp/pb state.
func decodeLZMA2(props, in []byte, outSize uint64) ([]byte, error) {
	if len(props) != 1 {
		return nil, fmt.Errorf("%w: LZMA2 coder needs 1 property byte, got %d", ErrCorrupt, len(props))
	}
	if outSize > maxFolderSize {
		return nil, fmt.Errorf("%w: LZMA2 output too large", ErrCorrupt)
	}
	p := props[0]
	if p > 40 {
		return nil, fmt.Errorf("%w: invalid LZMA2 dictionary property 0x%02x", ErrCorrupt, p)
	}
	var dictSize uint64
	if p == 40 {
		dictSize = 0xFFFFFFFF
	} else {
		dictSize = uint64(2|(p&1)) << (uint(p/2) + 11)
	}
	if outSize == 0 {
		return []byte{}, nil
	}
	core := newLzmaCore(3, 0, 2, dictSize, outSize)
	dictInit := false
	needProps := true
	pos := 0
	done := false
	for !done && uint64(len(core.out)) < outSize {
		if pos >= len(in) {
			return nil, fmt.Errorf("%w: LZMA2 stream truncated", ErrCorrupt)
		}
		ctrl := in[pos]
		pos++
		switch {
		case ctrl == 0x00:
			done = true
		case ctrl == 0x01 || ctrl == 0x02:
			// Uncompressed chunk. 0x01 resets the dictionary (and requires
			// new LZMA properties in the next LZMA chunk); 0x02 does not.
			if pos+2 > len(in) {
				return nil, errTruncated
			}
			csize := (int(in[pos])<<8 | int(in[pos+1])) + 1
			pos += 2
			if ctrl == 0x01 {
				core.ring.reset()
				dictInit = true
				needProps = true
			} else if !dictInit {
				return nil, fmt.Errorf("%w: LZMA2 stream does not start with dictionary reset", ErrCorrupt)
			}
			if csize > len(in)-pos {
				return nil, errTruncated
			}
			if uint64(len(core.out))+uint64(csize) > outSize {
				return nil, lzmaOverrun()
			}
			chunk := in[pos : pos+csize]
			for _, b := range chunk {
				core.ring.put(b)
			}
			core.out = append(core.out, chunk...)
			pos += csize
		case ctrl >= 0x80:
			// LZMA chunk.
			if pos+4 > len(in) {
				return nil, errTruncated
			}
			unpackSize := (uint32(ctrl&0x1F) << 16) | uint32(in[pos])<<8 | uint32(in[pos+1])
			unpackSize++
			packSize := (int(in[pos+2])<<8 | int(in[pos+3])) + 1
			pos += 4
			resetMode := (ctrl >> 5) & 3
			switch resetMode {
			case 3:
				// Dictionary reset + state reset + new properties.
				if pos >= len(in) {
					return nil, errTruncated
				}
				prop := in[pos]
				pos++
				lc, lp, pb, err := lzma2Props(prop)
				if err != nil {
					return nil, err
				}
				core.setProps(lc, lp, pb)
				core.ring.reset()
				dictInit = true
				needProps = false
			case 2:
				// State reset + new properties.
				if !dictInit {
					return nil, fmt.Errorf("%w: LZMA2 stream does not start with dictionary reset", ErrCorrupt)
				}
				if pos >= len(in) {
					return nil, errTruncated
				}
				prop := in[pos]
				pos++
				lc, lp, pb, err := lzma2Props(prop)
				if err != nil {
					return nil, err
				}
				core.setProps(lc, lp, pb)
				needProps = false
			case 1:
				// State reset, keep properties.
				if !dictInit {
					return nil, fmt.Errorf("%w: LZMA2 stream does not start with dictionary reset", ErrCorrupt)
				}
				if needProps {
					return nil, fmt.Errorf("%w: LZMA2 chunk without properties", ErrCorrupt)
				}
				core.setProps(core.lc, core.lp, core.pb)
			default:
				// No reset.
				if !dictInit {
					return nil, fmt.Errorf("%w: LZMA2 stream does not start with dictionary reset", ErrCorrupt)
				}
				if needProps {
					return nil, fmt.Errorf("%w: LZMA2 chunk without properties", ErrCorrupt)
				}
			}
			if packSize > len(in)-pos {
				return nil, errTruncated
			}
			if uint64(len(core.out))+uint64(unpackSize) > outSize {
				return nil, lzmaOverrun()
			}
			chunk := in[pos : pos+packSize]
			pos += packSize
			rd := &rangeDecoder{}
			if err := rd.init(chunk); err != nil {
				return nil, err
			}
			if err := core.decode(rd, uint64(unpackSize), false); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%w: invalid LZMA2 control byte 0x%02x", ErrCorrupt, ctrl)
		}
	}
	if uint64(len(core.out)) != outSize {
		return nil, fmt.Errorf("%w: LZMA2 stream ended early at %d of %d bytes", ErrCorrupt, len(core.out), outSize)
	}
	return core.out, nil
}

// lzma2Props decodes the lc/lp/pb property byte used in LZMA2 chunks.
func lzma2Props(prop byte) (lc, lp, pb uint, err error) {
	if prop >= 9*5*5 {
		return 0, 0, 0, fmt.Errorf("%w: invalid LZMA2 lc/lp/pb properties 0x%02x", ErrCorrupt, prop)
	}
	lc = uint(prop % 9)
	lp = uint((prop / 9) % 5)
	pb = uint(prop / 45)
	if lc+lp > 4 {
		return 0, 0, 0, fmt.Errorf("%w: invalid LZMA2 literal context bits", ErrCorrupt)
	}
	return lc, lp, pb, nil
}
