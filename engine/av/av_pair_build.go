package av

type avPairEnt struct {
	pat  []byte
	bit  uint64
	next int32
}

var avPairFold [256]byte

func init() {
	for i := 0; i < 256; i++ {
		c := byte(i)
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		avPairFold[i] = c
	}
}

func avPairPatOK(b byte) bool {
	return !(b >= 'A' && b <= 'Z')
}

func avPairKey(a, b byte) int {
	return int(avPairFold[a])<<8 | int(avPairFold[b])
}

func (m *avAC) buildPair(patterns [][]byte, ids []int32) {
	if m.fullMask == 0 {
		return
	}
	heads := make([]uint16, 65536)
	bits := make([]uint64, 1024)
	var ents []avPairEnt
	for pi, pat := range patterns {
		if len(pat) < 2 || !avPairPatOK(pat[0]) || !avPairPatOK(pat[1]) {
			return
		}
		for j := 2; j < len(pat); j++ {
			if !avPairPatOK(pat[j]) {
				return
			}
		}
		id := int32(pi)
		if ids != nil {
			if pi >= len(ids) {
				continue
			}
			id = ids[pi]
		}
		if id < 0 || id >= 64 || len(ents) >= 65534 {
			return
		}
		key := avPairKey(pat[0], pat[1])
		prev := int32(-1)
		if heads[key] != 0 {
			prev = int32(heads[key]) - 1
		}
		ents = append(ents, avPairEnt{pat: pat, bit: uint64(1) << uint(id), next: prev})
		heads[key] = uint16(len(ents))
		bits[key>>6] |= uint64(1) << uint(key&63)
	}
	if len(ents) == 0 {
		return
	}
	m.pairBits = bits
	m.pairHeads = heads
	m.pairEnts = ents
	m.pairOK = true
}
