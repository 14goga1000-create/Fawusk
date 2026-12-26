package lzma

type lzEncoder struct {
	m       *encModel
	rc      rangeEncoder
	data    []byte
	pos     int
	head    []int32
	prev    []int32
	depth   int
	maxBack int
}

func (e *lzEncoder) literal() {
	m := e.m
	pos := e.pos
	posState := uint32(pos) & m.posMask
	st := m.state
	var prev byte
	if pos > 0 {
		prev = e.data[pos-1]
	}
	matched := st >= kNumLitStates
	var match byte
	if matched {
		match = e.data[pos-1-int(m.rep[0])]
	}
	e.rc.encodeBit(&m.isMatch[st][posState], 0)
	m.encodeLiteral(&e.rc, uint64(pos), prev, e.data[pos], match, matched)
	switch {
	case st < 4:
		m.state = 0
	case st < 10:
		m.state = st - 3
	default:
		m.state = st - 6
	}
	e.pos++
}

func (e *lzEncoder) shortRep() {
	m := e.m
	st := m.state
	posState := uint32(e.pos) & m.posMask
	e.rc.encodeBit(&m.isMatch[st][posState], 1)
	e.rc.encodeBit(&m.isRep[st], 1)
	e.rc.encodeBit(&m.isRepG0[st], 0)
	e.rc.encodeBit(&m.isRep0Long[st][posState], 0)
	if st < kNumLitStates {
		m.state = 9
	} else {
		m.state = 11
	}
	e.pos++
}

func (e *lzEncoder) rep(idx int, length int) {
	m := e.m
	st := m.state
	posState := uint32(e.pos) & m.posMask
	e.rc.encodeBit(&m.isMatch[st][posState], 1)
	e.rc.encodeBit(&m.isRep[st], 1)
	if idx == 0 {
		e.rc.encodeBit(&m.isRepG0[st], 0)
		e.rc.encodeBit(&m.isRep0Long[st][posState], 1)
	} else {
		e.rc.encodeBit(&m.isRepG0[st], 1)
		if idx == 1 {
			e.rc.encodeBit(&m.isRepG1[st], 0)
		} else {
			e.rc.encodeBit(&m.isRepG1[st], 1)
			if idx == 2 {
				e.rc.encodeBit(&m.isRepG2[st], 0)
			} else {
				e.rc.encodeBit(&m.isRepG2[st], 1)
			}
		}
	}
	m.repLenDec.encode(&e.rc, posState, uint32(length))
	dist := m.rep[idx]
	if idx > 0 {
		copy(m.rep[1:idx+1], m.rep[0:idx])
		m.rep[0] = dist
	}
	if st < kNumLitStates {
		m.state = 8
	} else {
		m.state = 11
	}
	e.pos += length
}

func (e *lzEncoder) match(dist uint32, length int) {
	m := e.m
	st := m.state
	posState := uint32(e.pos) & m.posMask
	e.rc.encodeBit(&m.isMatch[st][posState], 1)
	e.rc.encodeBit(&m.isRep[st], 0)
	m.lenDec.encode(&e.rc, posState, uint32(length))
	lenState := uint32(length - 2)
	if lenState > 3 {
		lenState = 3
	}
	m.encodeDistance(&e.rc, lenState, dist)
	m.rep[3], m.rep[2], m.rep[1] = m.rep[2], m.rep[1], m.rep[0]
	m.rep[0] = dist
	if st < kNumLitStates {
		m.state = 7
	} else {
		m.state = 10
	}
	e.pos += length
}
