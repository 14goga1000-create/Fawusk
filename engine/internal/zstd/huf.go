package zstd

import "math/bits"

const hufMaxBits = 11

type hufEntry struct {
	symbol uint8
	nbBits uint8
}

type hufTable struct {
	maxBits uint8
	entries []hufEntry
}

// readHufTreeDescription parses a Huffman_Tree_Description (RFC 8878 4.2.1).
// It returns the decoding table and the number of bytes consumed.
func readHufTreeDescription(data []byte) (*hufTable, int, error) {
	if len(data) < 1 {
		return nil, 0, corruptf("missing Huffman tree description")
	}
	hb := data[0]
	var weights []uint8
	consumed := 0
	if hb >= 128 {
		n := int(hb) - 127
		nbytes := (n + 1) / 2
		if len(data) < 1+nbytes {
			return nil, 0, corruptf("truncated direct Huffman weights")
		}
		weights = make([]uint8, n)
		for i := 0; i < n; i++ {
			b := data[1+i/2]
			if i&1 == 0 {
				weights[i] = b >> 4
			} else {
				weights[i] = b & 0x0f
			}
		}
		consumed = 1 + nbytes
	} else {
		compSize := int(hb)
		if compSize == 0 || len(data) < 1+compSize {
			return nil, 0, corruptf("truncated FSE-compressed Huffman weights")
		}
		comp := data[1 : 1+compSize]
		norm, _, log, used, err := readFseNCount(comp, 255, 6)
		if err != nil {
			return nil, 0, err
		}
		tbl, err := buildFSETable(norm, log)
		if err != nil {
			return nil, 0, err
		}
		if used >= len(comp) {
			return nil, 0, corruptf("missing FSE bitstream for Huffman weights")
		}
		br, err := newRevBitReader(comp[used:])
		if err != nil {
			return nil, 0, err
		}
		weights, err = decodeHufWeightsFSE(&br, tbl)
		if err != nil {
			return nil, 0, err
		}
		consumed = 1 + compSize
	}
	if len(weights) == 0 || len(weights) > 255 {
		return nil, 0, corruptf("invalid number of Huffman weights: %d", len(weights))
	}

	// Deduce the weight of the last symbol.
	sum := 0
	for _, w := range weights {
		if w > hufMaxBits {
			return nil, 0, corruptf("Huffman weight %d too large", w)
		}
		if w > 0 {
			sum += 1 << (w - 1)
		}
	}
	if sum == 0 {
		return nil, 0, corruptf("Huffman tree has no symbols")
	}
	maxBits := bits.Len(uint(sum)) // highbit(sum)+1
	if maxBits > hufMaxBits {
		return nil, 0, corruptf("Huffman tree depth %d exceeds %d", maxBits, hufMaxBits)
	}
	rest := (1 << uint(maxBits)) - sum
	if rest <= 0 || rest&(rest-1) != 0 {
		return nil, 0, corruptf("invalid Huffman weight sum %d", sum)
	}
	lastWeight := bits.Len(uint(rest))
	if lastWeight > maxBits {
		return nil, 0, corruptf("invalid deduced Huffman weight %d", lastWeight)
	}
	weights = append(weights, uint8(lastWeight))
	for _, w := range weights {
		if int(w) > maxBits {
			return nil, 0, corruptf("Huffman weight %d exceeds tree depth %d", w, maxBits)
		}
	}

	// Build the lookup table: symbols sorted by weight (ascending), then by
	// natural order; the table index is the next maxBits bits of the stream.
	tableSize := 1 << uint(maxBits)
	entries := make([]hufEntry, tableSize)
	idx := 0
	for w := 1; w <= maxBits; w++ {
		nb := uint8(maxBits + 1 - w)
		slots := 1 << uint(w-1)
		for sym, sw := range weights {
			if int(sw) != w {
				continue
			}
			for k := 0; k < slots; k++ {
				if idx >= tableSize {
					return nil, 0, corruptf("Huffman table overflow")
				}
				entries[idx] = hufEntry{symbol: uint8(sym), nbBits: nb}
				idx++
			}
		}
	}
	if idx != tableSize {
		return nil, 0, corruptf("Huffman table incomplete")
	}
	return &hufTable{maxBits: uint8(maxBits), entries: entries}, consumed, nil
}

// decodeHufWeightsFSE decodes the two-state interleaved FSE bitstream that
// encodes Huffman weights.
func decodeHufWeightsFSE(br *revBitReader, tbl *fseTable) ([]uint8, error) {
	s1v, ok := br.read(tbl.log)
	if !ok {
		return nil, corruptf("truncated Huffman weights bitstream")
	}
	s2v, ok := br.read(tbl.log)
	if !ok {
		return nil, corruptf("truncated Huffman weights bitstream")
	}
	s1, s2 := int(s1v), int(s2v)
	weights := make([]uint8, 0, 128)
	appendWeight := func(w uint8) error {
		if len(weights) >= 255 {
			return corruptf("too many Huffman weights")
		}
		weights = append(weights, w)
		return nil
	}
	for {
		e1 := tbl.entries[s1]
		if err := appendWeight(e1.symbol); err != nil {
			return nil, err
		}
		v1, over1 := br.readPad(e1.nbBits)
		s1 = int(e1.newState) + int(v1)
		if over1 {
			e2 := tbl.entries[s2]
			if err := appendWeight(e2.symbol); err != nil {
				return nil, err
			}
			break
		}
		e2 := tbl.entries[s2]
		if err := appendWeight(e2.symbol); err != nil {
			return nil, err
		}
		v2, over2 := br.readPad(e2.nbBits)
		s2 = int(e2.newState) + int(v2)
		if over2 {
			e1b := tbl.entries[s1]
			if err := appendWeight(e1b.symbol); err != nil {
				return nil, err
			}
			break
		}
	}
	return weights, nil
}

// decodeHufStream decodes len(dst) symbols from one Huffman-coded stream.
// The whole stream must be consumed exactly.
func decodeHufStream(dst []byte, src []byte, tbl *hufTable) error {
	br, err := newRevBitReader(src)
	if err != nil {
		return err
	}
	maxBits := int(tbl.maxBits)
	for i := range dst {
		if br.bitPos <= 0 {
			return corruptf("Huffman stream underflow")
		}
		idx := br.peek(maxBits)
		e := tbl.entries[idx]
		nb := int(e.nbBits)
		if nb == 0 || nb > br.bitPos {
			return corruptf("Huffman stream truncated")
		}
		dst[i] = e.symbol
		br.bitPos -= nb
	}
	if br.bitPos != 0 {
		return corruptf("Huffman stream has %d unconsumed bits", br.bitPos)
	}
	return nil
}
