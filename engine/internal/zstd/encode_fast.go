package zstd

import "encoding/binary"

func (e *Encoder) lz77Fast(data []byte, blkStart, blkLen int, base int64) {
	e.lits = e.lits[:0]
	e.seqLL = e.seqLL[:0]
	e.seqML = e.seqML[:0]
	e.seqOff = e.seqOff[:0]
	head := e.m.head
	window := uint64(e.m.window)
	litStart := 0
	i := 0
	limit := blkLen - 3
	for i < limit {
		idx := blkStart + i
		v := binary.LittleEndian.Uint32(data[idx:])
		h := (v * 2654435761) >> (32 - matcherHashBits)
		hp := head[h]
		p := base + int64(idx)
		head[h] = p + 1
		if hp > 0 {
			cand := hp - 1
			d := p - cand
			if d > 0 && uint64(d) <= window {
				ci := int(cand - base)
				if ci >= 0 && ci < idx && binary.LittleEndian.Uint32(data[ci:]) == v {
					maxLen := blkLen - i
					l := 4
					if l < maxLen {
						l += matchLen(data, ci+4, idx+4, maxLen-4)
					}
					ll := i - litStart
					if ll > 0 {
						e.lits = append(e.lits, data[blkStart+litStart:idx]...)
					}
					e.seqLL = append(e.seqLL, uint32(ll))
					e.seqML = append(e.seqML, uint32(l))
					e.seqOff = append(e.seqOff, uint32(d))
					i += l
					litStart = i
					continue
				}
			}
		}
		i++
	}
	if litStart < blkLen {
		e.lits = append(e.lits, data[blkStart+litStart:blkStart+blkLen]...)
	}
}
