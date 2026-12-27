package faweng

import (
	"encoding/binary"
	"math/bits"
	"sync"
)

type fe1Models struct {
	isMatch  [16]uint16
	lit      [16][256]uint16
	lenTree  [512]uint16
	distSlot [32]uint16
}

func (m *fe1Models) reset() {
	for i := range m.isMatch {
		m.isMatch[i] = probInit
	}
	for c := range m.lit {
		for i := range m.lit[c] {
			m.lit[c][i] = probInit
		}
	}
	for i := range m.lenTree {
		m.lenTree[i] = probInit
	}
	for i := range m.distSlot {
		m.distSlot[i] = probInit
	}
}

type fe1Encoder struct {
	head []int32
	prev []int32
	m    fe1Models
	rc   rangeEncoder
}

var fe1EncoderPool = sync.Pool{New: func() any {
	return &fe1Encoder{head: make([]int32, fe1HashSize)}
}}

func acquireFE1Encoder() *fe1Encoder {
	e := fe1EncoderPool.Get().(*fe1Encoder)
	if cap(e.head) < fe1HashSize {
		e.head = make([]int32, fe1HashSize)
	}
	e.head = e.head[:fe1HashSize]
	return e
}

func releaseFE1Encoder(e *fe1Encoder) {
	e.rc.out = nil
	if cap(e.prev) > 8<<20 {
		e.prev = nil
	}
	fe1EncoderPool.Put(e)
}

func (e *fe1Encoder) encode(src []byte, level Level, dst []byte) []byte {
	if !validLevel(level) {
		level = LevelBalanced
	}
	maxChain := level.maxChain()
	if cap(e.prev) < len(src) {
		e.prev = make([]int32, len(src))
	} else {
		e.prev = e.prev[:len(src)]
	}
	head := e.head
	for i := range head {
		head[i] = -1
	}
	prev := e.prev
	e.m.reset()
	e.rc.reset(dst)
	m := &e.m
	rc := &e.rc
	n := len(src)
	pos := 0
	for pos < n {
		bestLen, bestDist := 0, 0
		var v uint32
		var h int
		haveHash := false
		if pos+fe1MinMatch <= n {
			v = binary.LittleEndian.Uint32(src[pos:])
			h = int((v * 2654435761) >> (32 - fe1HashBits))
			haveHash = true
			maxLen := n - pos
			if maxLen > fe1MaxMatch {
				maxLen = fe1MaxMatch
			}
			cand := int(head[h])
			steps := 0
			for cand >= 0 && steps < maxChain {
				dist := pos - cand
				if dist > fe1Window {
					break
				}
				if binary.LittleEndian.Uint32(src[cand:]) == v {
					l := 4 + fe1MatchLen(src[cand+4:], src[pos+4:], maxLen-4)
					if l > bestLen {
						bestLen, bestDist = l, dist
						if l == maxLen {
							break
						}
					}
				}
				pc := int(prev[cand])
				if pc >= cand {
					break
				}
				cand = pc
				steps++
			}
		}

		ctx := 0
		if pos > 0 {
			ctx = int(src[pos-1] >> 4)
		}
		if bestLen >= fe1MinMatch {
			rc.encodeBit(&m.isMatch[ctx], 1)
			encodeTree(rc, m.lenTree[:], 9, uint32(bestLen-fe1MinMatch))
			d := uint32(bestDist - 1)
			slot := bits.Len32(d)
			encodeTree(rc, m.distSlot[:], 5, uint32(slot))
			for i := slot - 1; i >= 0; i-- {
				rc.encodeDirect((d >> uint(i)) & 1)
			}
			end := pos + bestLen
			for ppos := pos; ppos < end; ppos++ {
				if ppos+fe1MinMatch <= n {
					hv := h
					if ppos != pos || !haveHash {
						hv = int((binary.LittleEndian.Uint32(src[ppos:]) * 2654435761) >> (32 - fe1HashBits))
					}
					prev[ppos] = head[hv]
					head[hv] = int32(ppos)
				}
			}
			pos = end
			continue
		}

		rc.encodeBit(&m.isMatch[ctx], 0)
		b := src[pos]
		idx := 1
		lp := &m.lit[ctx]
		for i := 7; i >= 0; i-- {
			bit := uint32((b >> uint(i)) & 1)
			rc.encodeBit(&lp[idx], bit)
			idx = idx<<1 | int(bit)
		}
		if haveHash {
			prev[pos] = head[h]
			head[h] = int32(pos)
		}
		pos++
	}
	return rc.finish()
}

// EncodeBlock compresses one block with the FE1 codec (LZ77 + adaptive range
// coding). The result is self-contained for a known uncompressed length.
// An empty input yields an empty slice.
func EncodeBlock(src []byte, level Level) []byte {
	if len(src) == 0 {
		return nil
	}
	e := acquireFE1Encoder()
	out := e.encode(src, level, nil)
	releaseFE1Encoder(e)
	return out
}

// DecodeBlock decodes one FE1 block that must expand to dstLen bytes.
// All reads are bounds-checked; malformed data returns ErrCorrupt.
func DecodeBlock(dstLen int, data []byte) ([]byte, error) {
	if dstLen < 0 || dstLen > MaxBlockSize {
		return nil, ErrCorrupt
	}
	if dstLen == 0 {
		if len(data) != 0 {
			return nil, ErrCorrupt
		}
		return []byte{}, nil
	}
	var m fe1Models
	m.reset()
	out := make([]byte, 0, dstLen)
	return decodeFE1Into(out, dstLen, data, &m)
}

// decodeFE1Into decodes into the capacity of out (reusing it when large enough)
// so sequential container readers can avoid allocating a block buffer per frame.
func decodeFE1Into(out []byte, dstLen int, data []byte, m *fe1Models) ([]byte, error) {
	if dstLen < 0 || dstLen > MaxBlockSize {
		return nil, ErrCorrupt
	}
	if dstLen == 0 {
		if len(data) != 0 {
			return nil, ErrCorrupt
		}
		return []byte{}, nil
	}
	d, err := newRangeDecoder(data)
	if err != nil {
		return nil, err
	}
	if cap(out) < dstLen {
		out = make([]byte, 0, dstLen)
	} else {
		out = out[:0]
	}
	for len(out) < dstLen {
		if d.err {
			return nil, ErrCorrupt
		}
		ctx := 0
		if len(out) > 0 {
			ctx = int(out[len(out)-1] >> 4)
		}
		if d.decodeBit(&m.isMatch[ctx]) == 0 {
			lp := &m.lit[ctx]
			idx := 1
			for i := 0; i < 8; i++ {
				bit := d.decodeBit(&lp[idx])
				idx = idx<<1 | int(bit)
				if d.err {
					return nil, ErrCorrupt
				}
			}
			if len(out) >= dstLen {
				return nil, ErrCorrupt
			}
			out = append(out, byte(idx-256))
			continue
		}
		lenSym, err := decodeTree(d, m.lenTree[:], 9)
		if err != nil {
			return nil, err
		}
		if lenSym > fe1MaxMatch-fe1MinMatch {
			return nil, ErrCorrupt
		}
		l := int(lenSym) + fe1MinMatch
		slot, err := decodeTree(d, m.distSlot[:], 5)
		if err != nil {
			return nil, err
		}
		if slot > 20 {
			return nil, ErrCorrupt
		}
		var low uint32
		for i := slot; i > 0; i-- {
			low = low<<1 | d.decodeDirect()
		}
		if d.err {
			return nil, ErrCorrupt
		}
		dist := int(low) + 1
		if dist < 1 || dist > fe1Window || dist > len(out) || l > dstLen-len(out) {
			return nil, ErrCorrupt
		}
		start := len(out) - dist
		for i := 0; i < l; i++ {
			out = append(out, out[start+i])
		}
		if d.err {
			return nil, ErrCorrupt
		}
	}
	return out, nil
}
