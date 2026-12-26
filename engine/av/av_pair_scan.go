package av

func (m *avAC) scanPairMask(data []byte) uint64 {
	n := len(data)
	if n < 2 {
		return 0
	}
	bits := m.pairBits
	fold := &avPairFold
	full := m.fullMask
	var mask uint64
	prev := fold[data[0]]
	for i := 1; i < n; i++ {
		cur := fold[data[i]]
		key := int(prev)<<8 | int(cur)
		if bits[key>>6]&(uint64(1)<<uint(key&63)) != 0 {
			for e := int32(m.pairHeads[key]) - 1; e >= 0; {
				ent := &m.pairEnts[e]
				if avPairMatch(data[i-1:], ent.pat) {
					mask |= ent.bit
					if mask == full {
						return mask
					}
				}
				e = ent.next
			}
		}
		prev = cur
	}
	return mask
}

func avPairMatch(data, pat []byte) bool {
	if len(data) < len(pat) {
		return false
	}
	for j := 2; j < len(pat); j++ {
		c := data[j]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != pat[j] {
			return false
		}
	}
	return true
}
