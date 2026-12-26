package deflate

// buildCodeLengths computes length-limited canonical Huffman code lengths for
// the given symbol frequencies and stores them in lens (zero for unused
// symbols). If only one symbol is used it receives length 1; no symbol used
// leaves the tree empty. For two or more symbols the result is a complete
// prefix code.
//
// A plain Huffman tree is built first (O(n) with the two-queue algorithm on
// sorted leaves). In the rare case where its maximum depth exceeds maxBits,
// the optimal length-limited package-merge algorithm is used instead.
func buildCodeLengths(freq []int32, maxBits int, lens []uint8) {
	for i := range lens {
		lens[i] = 0
	}
	var activeBuf [literalSymbols]int
	active := activeBuf[:0]
	for sym, f := range freq {
		if f > 0 {
			active = append(active, sym)
		}
	}
	n := len(active)
	if n == 0 {
		return
	}
	if n == 1 {
		lens[active[0]] = 1
		return
	}
	// Sort active symbols by (frequency, symbol) ascending; the two-queue
	// Huffman construction requires leaves in nondecreasing weight order.
	for i := 1; i < n; i++ {
		s := active[i]
		fs := freq[s]
		j := i - 1
		for j >= 0 && (freq[active[j]] > fs || (freq[active[j]] == fs && active[j] > s)) {
			active[j+1] = active[j]
			j--
		}
		active[j+1] = s
	}
	maxLen := plainHuffmanLengths(freq, active, lens)
	if maxLen <= maxBits {
		return
	}
	for i := range lens {
		lens[i] = 0
	}
	packageMergeLengths(freq, active, maxBits, lens)
	if !validCompleteLengths(lens, maxBits) {
		// Defensive fallback: never let a malformed limited tree reach the
		// bitstream. A simple complete d/d+1 tree always fits n <= 2^maxBits.
		for i := range lens {
			lens[i] = 0
		}
		balancedLengths(active, lens)
	}
}

// validCompleteLengths reports whether lens form a complete (Kraft sum == 1)
// prefix code over at least two symbols with every code length in 1..maxBits.
func validCompleteLengths(lens []uint8, maxBits int) bool {
	var count [maxCodeBits + 1]int
	total := 0
	for _, l := range lens {
		if l == 0 {
			continue
		}
		if int(l) > maxBits {
			return false
		}
		count[l]++
		total++
	}
	if total < 2 {
		return false
	}
	var sum uint64
	for bits := 1; bits <= maxBits; bits++ {
		sum += uint64(count[bits]) << uint(maxBits-bits)
	}
	return sum == uint64(1)<<uint(maxBits)
}

// balancedLengths assigns a complete d/d+1 code tree to active symbols sorted
// by ascending frequency, giving the shorter codes to the more frequent ones.
// It is only used as a defensive fallback if package-merge ever misbehaves.
func balancedLengths(active []int, lens []uint8) {
	n := len(active)
	if n == 0 {
		return
	}
	if n == 1 {
		lens[active[0]] = 1
		return
	}
	d := 0
	for (1 << uint(d+1)) <= n {
		d++
	}
	base := 1 << uint(d)
	long := 2 * (n - base) // this many least-frequent symbols get length d+1
	for i, sym := range active {
		if i < long {
			lens[sym] = uint8(d + 1)
		} else {
			lens[sym] = uint8(d)
		}
	}
}

// plainHuffmanLengths builds an unrestricted Huffman tree for sorted active
// symbols using two sorted queues (leaves and internal nodes) and returns the
// maximum code length.
func plainHuffmanLengths(freq []int32, active []int, lens []uint8) int {
	const maxNodes = 2 * literalSymbols
	var weight [maxNodes]int64
	var parent [maxNodes]int32
	n := len(active)
	for i, sym := range active {
		weight[i] = int64(freq[sym])
		parent[i] = -1
	}
	nextID := n
	li := 0
	iq := n // first unpopped internal node; live internal nodes are [iq, nextID)
	for nextID < 2*n-1 {
		var a, b int32
		for pick := 0; pick < 2; pick++ {
			var id int32
			if iq >= nextID || (li < n && weight[li] <= weight[iq]) {
				id = int32(li)
				li++
			} else {
				id = int32(iq)
				iq++
			}
			if pick == 0 {
				a = id
			} else {
				b = id
			}
		}
		id := int32(nextID)
		nextID++
		weight[id] = weight[a] + weight[b]
		parent[id] = -1
		parent[a] = id
		parent[b] = id
	}
	maxLen := 0
	for i := 0; i < n; i++ {
		d := 0
		for p := parent[i]; p != -1; p = parent[p] {
			d++
		}
		lens[active[i]] = uint8(d)
		if d > maxLen {
			maxLen = d
		}
	}
	return maxLen
}

// pmItem is a package-merge coin/package. counts holds, for every active
// symbol (index into the sorted active list), how many times that symbol
// occurs in this item. Multiplicities matter: a package may combine two
// sub-items that both contain the same symbol. Counts are saturated at 255;
// a selected item's true count can never exceed maxBits (<= 15), so
// saturation of unselected items cannot affect the resulting lengths.
type pmItem struct {
	weight int64
	counts [literalSymbols]uint8
}

// packageMergeLengths implements the package-merge algorithm for optimal
// length-limited Huffman codes. active must be sorted by (frequency, symbol)
// ascending and maxBits must satisfy n <= 2^maxBits (always true for the
// alphabets used by DEFLATE with maxBits 15, or 7 for the 19 code lengths).
func packageMergeLengths(freq []int32, active []int, maxBits int, lens []uint8) {
	n := len(active)
	if n == 0 {
		return
	}
	if n == 1 {
		lens[active[0]] = 1
		return
	}
	need := 2*n - 2
	coins := make([]pmItem, n)
	for i, sym := range active {
		coins[i].weight = int64(freq[sym])
		coins[i].counts[i] = 1
	}
	prev := make([]pmItem, n, need)
	copy(prev, coins)
	cur := make([]pmItem, 0, need)
	pkgs := make([]pmItem, 0, need/2+1)
	for level := 2; level <= maxBits; level++ {
		// Pair adjacent items of the previous level into packages. Because the
		// list is sorted by weight, the package list is sorted as well.
		pkgs = pkgs[:0]
		for i := 0; i+1 < len(prev); i += 2 {
			it := pmItem{weight: prev[i].weight + prev[i+1].weight}
			a, b := &prev[i].counts, &prev[i+1].counts
			for k := 0; k < n; k++ {
				s := int(a[k]) + int(b[k])
				if s > 255 {
					s = 255
				}
				it.counts[k] = uint8(s)
			}
			pkgs = append(pkgs, it)
		}
		// Merge the original coins with the packages, keeping the smallest
		// 2n-2 items (larger ones can never be selected later).
		cur = cur[:0]
		i, j := 0, 0
		for len(cur) < need && (i < n || j < len(pkgs)) {
			if j >= len(pkgs) || (i < n && coins[i].weight <= pkgs[j].weight) {
				cur = append(cur, coins[i])
				i++
			} else {
				cur = append(cur, pkgs[j])
				j++
			}
		}
		prev, cur = cur, prev
	}
	var counts [literalSymbols]uint16
	limit := need
	if len(prev) < limit {
		limit = len(prev)
	}
	for k := 0; k < limit; k++ {
		for i := 0; i < n; i++ {
			counts[i] += uint16(prev[k].counts[i])
		}
	}
	for i, sym := range active {
		lens[sym] = uint8(counts[i])
	}
}
