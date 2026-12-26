package lzma

func (ld *lenDecoder) encode(rc *rangeEncoder, posState uint32, length uint32) {
	l := length - kMatchMinLen
	if l < 8 {
		rc.encodeBit(&ld.choice, 0)
		rc.bitTree(ld.low[posState][:], 3, l)
		return
	}
	rc.encodeBit(&ld.choice, 1)
	if l < 16 {
		rc.encodeBit(&ld.choice2, 0)
		rc.bitTree(ld.mid[posState][:], 3, l-8)
		return
	}
	rc.encodeBit(&ld.choice2, 1)
	rc.bitTree(ld.high[:], 8, l-16)
}

func (m *encModel) litState(total uint64, prev byte) uint32 {
	return (uint32(uint32(total)&m.lpMask) << m.lc) + (uint32(prev) >> (8 - m.lc))
}

func (m *encModel) encodeLiteral(rc *rangeEncoder, total uint64, prev, cur, match byte, matched bool) {
	probs := m.litProbs[m.litState(total, prev)*0x300:]
	symbol := uint32(1)
	i := 7
	if matched {
		mb := match
		for ; i >= 0; i-- {
			bit := uint32(cur>>uint(i)) & 1
			matchBit := uint32(mb>>7) & 1
			mb <<= 1
			rc.encodeBit(&probs[((1+matchBit)<<8)+symbol], bit)
			symbol = symbol<<1 | bit
			if matchBit != bit {
				i--
				break
			}
		}
	}
	for ; i >= 0; i-- {
		bit := uint32(cur>>uint(i)) & 1
		rc.encodeBit(&probs[symbol], bit)
		symbol = symbol<<1 | bit
	}
}
