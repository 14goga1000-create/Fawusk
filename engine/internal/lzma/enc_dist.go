package lzma

func distSlot(dist uint32) uint32 {
	if dist < 4 {
		return dist
	}
	msb := uint32(0)
	for x := dist; x > 1; x >>= 1 {
		msb++
	}
	return 2*msb + ((dist >> (msb - 1)) & 1)
}

func (m *encModel) encodeDistance(rc *rangeEncoder, lenState, dist uint32) {
	slot := distSlot(dist)
	rc.bitTree(m.posSlot[lenState][:], kNumPosSlotBits, slot)
	if slot < 4 {
		return
	}
	direct := (slot >> 1) - 1
	baseStart := (2 | (slot & 1)) << direct
	if slot < kEndPosModelIndex {
		base := baseStart - slot
		rc.revBitTree(m.posDec[base:], direct, dist-baseStart)
		return
	}
	rc.directBits((dist-baseStart)>>kNumAlignBits, direct-kNumAlignBits)
	rc.revBitTree(m.align[:], kNumAlignBits, dist&0xF)
}
