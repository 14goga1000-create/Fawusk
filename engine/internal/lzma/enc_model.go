package lzma

// encModel mirrors lzmaCore probability state for encoding.
type encModel struct {
	lc, lp, pb uint32
	posMask    uint32
	lpMask     uint32
	state      uint32
	rep        [4]uint32

	isMatch    [kNumStates][kNumPosStatesMax]uint16
	isRep      [kNumStates]uint16
	isRepG0    [kNumStates]uint16
	isRepG1    [kNumStates]uint16
	isRepG2    [kNumStates]uint16
	isRep0Long [kNumStates][kNumPosStatesMax]uint16
	posSlot    [kNumLenToPosState][1 << kNumPosSlotBits]uint16
	posDec     [kSpecPosSize + 1]uint16
	align      [1 << kNumAlignBits]uint16
	lenDec     lenDecoder
	repLenDec  lenDecoder
	litProbs   []uint16
}

func newEncModel(lc, lp, pb uint32) *encModel {
	m := &encModel{lc: lc, lp: lp, pb: pb}
	m.posMask = (1 << pb) - 1
	m.lpMask = (1 << lp) - 1
	m.litProbs = make([]uint16, 0x300<<(lc+lp))
	m.reset()
	return m
}

func (m *encModel) reset() {
	m.state = 0
	m.rep = [4]uint32{}
	for i := range m.isMatch {
		m.isRep[i] = kProbInit
		m.isRepG0[i] = kProbInit
		m.isRepG1[i] = kProbInit
		m.isRepG2[i] = kProbInit
		for j := range m.isMatch[i] {
			m.isMatch[i][j] = kProbInit
			m.isRep0Long[i][j] = kProbInit
		}
	}
	for i := range m.posSlot {
		for j := range m.posSlot[i] {
			m.posSlot[i][j] = kProbInit
		}
	}
	for i := range m.posDec {
		m.posDec[i] = kProbInit
	}
	for i := range m.align {
		m.align[i] = kProbInit
	}
	for i := range m.litProbs {
		m.litProbs[i] = kProbInit
	}
	m.lenDec.reset()
	m.repLenDec.reset()
}
