package zstd

import "math/bits"

// fseEntry is one cell of an FSE decoding table (RFC 8878 section 4.1).
type fseEntry struct {
	symbol   uint8
	nbBits   uint8
	newState uint16
}

type fseTable struct {
	log     uint8
	entries []fseEntry
}

func newRLEFseTable(symbol uint8) *fseTable {
	return &fseTable{log: 0, entries: []fseEntry{{symbol: symbol}}}
}

// buildFSETable converts a normalized distribution (sum of |counts| ==
// 1<<accuracyLog, -1 meaning "less than one") into a decoding table.
func buildFSETable(norm []int16, accuracyLog uint8) (*fseTable, error) {
	if accuracyLog > 15 {
		return nil, corruptf("FSE accuracy log too large: %d", accuracyLog)
	}
	tableSize := 1 << accuracyLog
	var symbolNext [256]uint16
	table := make([]fseEntry, tableSize)
	highThreshold := tableSize - 1
	sum := 0
	for s, c := range norm {
		if c == -1 {
			if highThreshold < 0 {
				return nil, corruptf("too many low-probability symbols in FSE table")
			}
			table[highThreshold].symbol = uint8(s)
			highThreshold--
			symbolNext[s] = 1
			sum++
		} else if c > 0 {
			symbolNext[s] = uint16(c)
			sum += int(c)
		} else if c < -1 {
			return nil, corruptf("invalid normalized probability %d", c)
		}
	}
	if sum != tableSize {
		return nil, corruptf("FSE distribution sums to %d, want %d", sum, tableSize)
	}
	step := (tableSize >> 1) + (tableSize >> 3) + 3
	mask := tableSize - 1
	pos := 0
	for s, c := range norm {
		if c <= 0 {
			continue
		}
		for i := 0; i < int(c); i++ {
			table[pos].symbol = uint8(s)
			pos = (pos + step) & mask
			for pos > highThreshold {
				pos = (pos + step) & mask
			}
		}
	}
	if pos != 0 {
		return nil, corruptf("FSE table spread did not close")
	}
	for u := 0; u < tableSize; u++ {
		s := table[u].symbol
		next := symbolNext[s]
		symbolNext[s] = next + 1
		nb := int(accuracyLog) - (bits.Len16(next) - 1)
		if nb < 0 || nb > 15 {
			return nil, corruptf("invalid FSE state width")
		}
		table[u].nbBits = uint8(nb)
		table[u].newState = uint16((int(next) << uint(nb)) - tableSize)
	}
	return &fseTable{log: accuracyLog, entries: table}, nil
}

// readFseNCount parses an FSE table description (normalized counts) from
// data.  It returns the counts (length maxSymbol+1), the number of symbols
// seen, the accuracy log and the number of bytes consumed.
func readFseNCount(data []byte, maxSymbol int, maxLog uint8) (norm []int16, nSymbols int, log uint8, bytesUsed int, err error) {
	if len(data) == 0 {
		return nil, 0, 0, 0, corruptf("empty FSE table description")
	}
	if maxSymbol < 0 || maxSymbol > 255 {
		return nil, 0, 0, 0, corruptf("invalid FSE symbol range")
	}
	br := fwdBitReader{data: data}
	low4, ok := br.peek(4)
	if !ok {
		return nil, 0, 0, 0, corruptf("truncated FSE accuracy log")
	}
	br.consume(4)
	log = uint8(low4) + 5
	if log > maxLog {
		return nil, 0, 0, 0, corruptf("FSE accuracy log %d exceeds maximum %d", log, maxLog)
	}
	tableSize := 1 << log
	remaining := tableSize + 1
	threshold := tableSize
	nbBits := int(log) + 1
	norm = make([]int16, maxSymbol+1)
	charnum := 0
	previous0 := false
	for remaining > 1 && charnum <= maxSymbol {
		if previous0 {
			n0 := charnum
			for {
				f, ok := br.peek(2)
				if !ok {
					return nil, 0, 0, 0, corruptf("truncated FSE zero run")
				}
				br.consume(2)
				if f == 3 {
					n0 += 3
					if n0 > maxSymbol {
						return nil, 0, 0, 0, corruptf("FSE zero run exceeds symbol range")
					}
					continue
				}
				n0 += int(f)
				break
			}
			if n0 > maxSymbol {
				return nil, 0, 0, 0, corruptf("FSE zero run exceeds symbol range")
			}
			for charnum < n0 {
				norm[charnum] = 0
				charnum++
			}
			previous0 = false
			if charnum > maxSymbol {
				break
			}
		}
		maxVal := (2*threshold - 1) - remaining
		low, ok := br.peek(nbBits - 1)
		if !ok {
			return nil, 0, 0, 0, corruptf("truncated FSE table description")
		}
		var value int
		if int(low) < maxVal {
			br.consume(nbBits - 1)
			value = int(low)
		} else {
			full, ok := br.peek(nbBits)
			if !ok {
				return nil, 0, 0, 0, corruptf("truncated FSE table description")
			}
			br.consume(nbBits)
			value = int(full)
			if value >= threshold {
				value -= maxVal
			}
		}
		count := value - 1
		if count > 32767 || count < -1 {
			return nil, 0, 0, 0, corruptf("invalid FSE probability")
		}
		norm[charnum] = int16(count)
		charnum++
		if count < 0 {
			remaining -= -count
		} else {
			remaining -= count
		}
		previous0 = count == 0
		for remaining < threshold {
			nbBits--
			threshold >>= 1
		}
		if nbBits < 1 {
			return nil, 0, 0, 0, corruptf("invalid FSE bit width")
		}
	}
	if remaining != 1 {
		return nil, 0, 0, 0, corruptf("FSE distribution incomplete (remaining=%d)", remaining)
	}
	bytesUsed = (br.bitPos + 7) / 8
	if bytesUsed > len(data) || bytesUsed == 0 {
		return nil, 0, 0, 0, corruptf("FSE table description overruns input")
	}
	return norm[:charnum], charnum, log, bytesUsed, nil
}

// Predefined normalized distributions from RFC 8878 section 3.1.1.3.2.2.
var (
	llDefaultNorm = []int16{
		4, 3, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 1, 1, 1,
		2, 2, 2, 2, 2, 2, 2, 2, 2, 3, 2, 1, 1, 1, 1, 1,
		-1, -1, -1, -1,
	}
	mlDefaultNorm = []int16{
		1, 4, 3, 2, 2, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1,
		1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
		1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, -1, -1,
		-1, -1, -1, -1, -1,
	}
	ofDefaultNorm = []int16{
		1, 1, 1, 1, 1, 1, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1,
		1, 1, 1, 1, 1, 1, 1, 1, -1, -1, -1, -1, -1,
	}

	llPredefinedTable *fseTable
	mlPredefinedTable *fseTable
	ofPredefinedTable *fseTable

	// Encoding tables derived from the predefined decoding tables (used by
	// the encoder).
	llPredefinedEnc *fseEncTable
	mlPredefinedEnc *fseEncTable
	ofPredefinedEnc *fseEncTable
)

// Length/offset code tables (RFC 8878 tables 16 and 17).
var (
	llBaseTab = [36]uint32{
		0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
		16, 18, 20, 22, 24, 28, 32, 40, 48, 64, 128, 256, 512, 1024,
		2048, 4096, 8192, 16384, 32768, 65536,
	}
	llBitsTab = [36]uint8{
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		1, 1, 1, 1, 2, 2, 3, 3, 4, 6, 7, 8, 9, 10, 11, 12,
		13, 14, 15, 16,
	}
	mlBaseTab = [53]uint32{
		3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18,
		19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34,
		35, 37, 39, 41, 43, 47, 51, 59, 67, 83, 99, 131, 259, 515, 1027, 2051,
		4099, 8195, 16387, 32771, 65539,
	}
	mlBitsTab = [53]uint8{
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
		1, 1, 1, 1, 2, 2, 3, 3, 4, 4, 5, 7, 8, 9, 10, 11,
		12, 13, 14, 15, 16,
	}
)

func init() {
	var err error
	if llPredefinedTable, err = buildFSETable(llDefaultNorm, 6); err != nil {
		panic("zstd: bad predefined LL table: " + err.Error())
	}
	if mlPredefinedTable, err = buildFSETable(mlDefaultNorm, 6); err != nil {
		panic("zstd: bad predefined ML table: " + err.Error())
	}
	if ofPredefinedTable, err = buildFSETable(ofDefaultNorm, 5); err != nil {
		panic("zstd: bad predefined OF table: " + err.Error())
	}
	if llPredefinedEnc, err = buildFseEncTable(llPredefinedTable); err != nil {
		panic("zstd: bad predefined LL encoding table: " + err.Error())
	}
	if mlPredefinedEnc, err = buildFseEncTable(mlPredefinedTable); err != nil {
		panic("zstd: bad predefined ML encoding table: " + err.Error())
	}
	if ofPredefinedEnc, err = buildFseEncTable(ofPredefinedTable); err != nil {
		panic("zstd: bad predefined OF encoding table: " + err.Error())
	}
}

// fseEncEntry describes how to encode one symbol when the decoder's state
// after this symbol is t: the decoder state that decodes the symbol is
// "state" and the bit field "bits" of width nb advances it to t.
type fseEncEntry struct {
	state uint16
	bits  uint16
	nb    uint8
}

type fseEncTable struct {
	log     uint8
	entries [][]fseEncEntry // indexed by [symbol][nextState]
}

// buildFseEncTable inverts a decoding table.  For every symbol and every
// possible next decoder state t there is exactly one state u with
// T[u].symbol == symbol and T[u].newState <= t < T[u].newState+2^T[u].nbBits.
func buildFseEncTable(t *fseTable) (*fseEncTable, error) {
	n := len(t.entries)
	var maxSym int
	for _, e := range t.entries {
		if int(e.symbol) > maxSym {
			maxSym = int(e.symbol)
		}
	}
	entries := make([][]fseEncEntry, maxSym+1)
	seen := make([][]bool, maxSym+1)
	for sym := range entries {
		entries[sym] = make([]fseEncEntry, n)
		seen[sym] = make([]bool, n)
	}
	for u, e := range t.entries {
		sym := int(e.symbol)
		nb := int(e.nbBits)
		cnt := 1 << uint(nb)
		base := int(e.newState)
		for x := 0; x < cnt; x++ {
			target := base + x
			if target >= n {
				return nil, corruptf("FSE encoding table overflow")
			}
			if seen[sym][target] {
				return nil, corruptf("FSE encoding table for symbol %d is not a bijection", sym)
			}
			seen[sym][target] = true
			entries[sym][target] = fseEncEntry{state: uint16(u), bits: uint16(x), nb: e.nbBits}
		}
	}
	used := make([]bool, maxSym+1)
	for _, e := range t.entries {
		used[e.symbol] = true
	}
	for sym, u := range used {
		if !u {
			entries[sym] = nil
			continue
		}
		for _, ok := range seen[sym] {
			if !ok {
				return nil, corruptf("FSE encoding table for symbol %d is not a bijection", sym)
			}
		}
	}
	return &fseEncTable{log: t.log, entries: entries}, nil
}
