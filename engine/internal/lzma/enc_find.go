package lzma

const (
	lzLC       = 3
	lzLP       = 0
	lzPB       = 2
	lzProp     = (lzPB*5+lzLP)*9 + lzLC
	lzHeadBits = 15
)

func lzMatchLen(d []byte, a, b, max int) int {
	n := 0
	for n < max && d[a+n] == d[b+n] {
		n++
	}
	return n
}

func (e *lzEncoder) hashAt(p int) int {
	d := e.data
	return int((uint32(d[p])<<10 ^ uint32(d[p+1])<<5 ^ uint32(d[p+2])) & ((1 << lzHeadBits) - 1))
}

func (e *lzEncoder) insert(p int) {
	if p+2 >= len(e.data) {
		return
	}
	h := e.hashAt(p)
	e.prev[p] = e.head[h]
	e.head[h] = int32(p + 1)
}

func (e *lzEncoder) findNew(pos int) (bestLen int, bestDist uint32) {
	maxLen := len(e.data) - pos
	if maxLen > kMatchMaxLen {
		maxLen = kMatchMaxLen
	}
	if maxLen < 3 {
		return 0, 0
	}
	h := e.hashAt(pos)
	cand := int(e.head[h]) - 1
	minCand := pos - e.maxBack
	if minCand < 0 {
		minCand = 0
	}
	for depth := 0; depth < e.depth && cand >= minCand; depth++ {
		if e.data[cand+bestLen] == e.data[pos+bestLen] {
			l := lzMatchLen(e.data, cand, pos, maxLen)
			if l > bestLen {
				bestLen = l
				bestDist = uint32(pos - cand - 1)
				if l == maxLen {
					break
				}
			}
		}
		cand = int(e.prev[cand]) - 1
	}
	if bestLen < 3 {
		return 0, 0
	}
	return bestLen, bestDist
}

func (e *lzEncoder) repLenAt(pos, idx int) int {
	dist := int(e.m.rep[idx])
	if dist >= pos || dist >= e.maxBack {
		return 0
	}
	maxLen := len(e.data) - pos
	if maxLen > kMatchMaxLen {
		maxLen = kMatchMaxLen
	}
	return lzMatchLen(e.data, pos-1-dist, pos, maxLen)
}
