package deflate

// huffEntry is one slot of a Huffman lookup table.
//   - bits == 0: invalid/unused slot
//   - bits in 1..15: leaf, sym is the symbol and bits the code length
//   - bits == huffSubtable: root of a secondary table at subs[sub]
type huffEntry struct {
	sym  uint16
	bits uint8
	sub  uint32
}

// huffTable is a two-level canonical Huffman decoding table. Codes up to
// primaryBits long are resolved directly from primary; longer codes index a
// secondary table stored in subs. Empty trees (all lengths zero) are allowed
// for the distance alphabet; touching an unused code returns ErrCorrupt.
type huffTable struct {
	primary [primarySize]huffEntry
	subs    []huffEntry
	subBits uint8
}

// build constructs the lookup table from per-symbol code lengths. It rejects
// over-subscribed trees and lengths above 15 bits; incomplete trees are
// accepted (single-code trees and the empty distance alphabet are legal in
// RFC 1951) and decode as errors if an unused code is encountered.
func (t *huffTable) build(lengths []uint8) error {
	var count [maxCodeBits + 1]int
	total := 0
	maxLen := 0
	for _, l := range lengths {
		if l > maxCodeBits {
			return ErrCorrupt
		}
		if l != 0 {
			count[l]++
			total++
			if int(l) > maxLen {
				maxLen = int(l)
			}
		}
	}
	t.primary = [primarySize]huffEntry{}
	t.subs = t.subs[:0]
	t.subBits = 0
	if total == 0 {
		return nil
	}
	left := 1
	for bits := 1; bits <= maxLen; bits++ {
		left <<= 1
		left -= count[bits]
		if left < 0 {
			return ErrCorrupt
		}
	}
	var nextCode [maxCodeBits + 1]int
	code := 0
	for bits := 1; bits <= maxLen; bits++ {
		code = (code + count[bits-1]) << 1
		nextCode[bits] = code
	}
	subSize := 0
	if maxLen > primaryBits {
		t.subBits = uint8(maxLen - primaryBits)
		subSize = 1 << t.subBits
	}
	for sym, l := range lengths {
		if l == 0 {
			continue
		}
		ln := int(l)
		c := nextCode[ln]
		nextCode[ln]++
		rev := int(reverseBits(uint32(c), ln))
		leaf := huffEntry{sym: uint16(sym), bits: l}
		if ln <= primaryBits {
			step := 1 << ln
			for i := rev; i < primarySize; i += step {
				t.primary[i] = leaf
			}
			continue
		}
		prefix := rev & primaryMask
		root := &t.primary[prefix]
		var off uint32
		if root.bits == 0 {
			off = uint32(len(t.subs))
			for k := 0; k < subSize; k++ {
				t.subs = append(t.subs, huffEntry{})
			}
			t.primary[prefix] = huffEntry{bits: huffSubtable, sub: off}
		} else if root.bits == huffSubtable {
			off = root.sub
		} else {
			return ErrCorrupt
		}
		step := 1 << (ln - primaryBits)
		for j := rev >> primaryBits; j < subSize; j += step {
			t.subs[off+uint32(j)] = leaf
		}
	}
	return nil
}

// reverseBits reverses the low n bits of v.
func reverseBits(v uint32, n int) uint32 {
	var r uint32
	for i := 0; i < n; i++ {
		r = r<<1 | (v & 1)
		v >>= 1
	}
	return r
}

// reverseCode reverses the low n bits of a canonical code for an LSB-first
// bit writer.
func reverseCode(v uint16, n int) uint16 {
	var r uint16
	for i := 0; i < n; i++ {
		r = r<<1 | (v & 1)
		v >>= 1
	}
	return r
}

// buildCodes converts canonical code lengths into bit-reversed codes ready to
// be handed to bitWriter.writeBits.
func buildCodes(lens []uint8, codes []uint16) {
	var count [maxCodeBits + 1]int
	for _, l := range lens {
		if l != 0 {
			count[l]++
		}
	}
	var next [maxCodeBits + 1]uint16
	var code uint16
	for bits := 1; bits <= maxCodeBits; bits++ {
		code = (code + uint16(count[bits-1])) << 1
		next[bits] = code
	}
	for sym, l := range lens {
		if l != 0 {
			codes[sym] = reverseCode(next[l], int(l))
			next[l]++
		}
	}
}

// Fixed Huffman tables and the code tables derived from them.
var (
	fixedLit       huffTable
	fixedDist      huffTable
	fixedLitLens   [288]uint8
	fixedDistLens  [32]uint8
	fixedLitCodes  [288]uint16
	fixedDistCodes [32]uint16
)

func init() {
	for i := 0; i < 144; i++ {
		fixedLitLens[i] = 8
	}
	for i := 144; i < 256; i++ {
		fixedLitLens[i] = 9
	}
	for i := 256; i < 280; i++ {
		fixedLitLens[i] = 7
	}
	for i := 280; i < 288; i++ {
		fixedLitLens[i] = 8
	}
	for i := 0; i < 32; i++ {
		fixedDistLens[i] = 5
	}
	if err := fixedLit.build(fixedLitLens[:]); err != nil {
		panic(err)
	}
	if err := fixedDist.build(fixedDistLens[:]); err != nil {
		panic(err)
	}
	buildCodes(fixedLitLens[:], fixedLitCodes[:])
	buildCodes(fixedDistLens[:], fixedDistCodes[:])
}
