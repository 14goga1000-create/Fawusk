package av

// Aho-Corasick matchers for CustomAV v2.
//
// The v1 streaming scanner re-scanned every overlapping window with
// bytes.Contains for each "contains" signature and each lowercase term, and
// ran regexes for the contextual rules on every text line. The v2 matchers
// process every new byte exactly once. Root transitions are a flat [256]int32
// table (the common "not a pattern start" path is one lookup); non-root nodes
// keep small edge slices so memory stays proportional to the patterns.

type avACOut struct {
	id   int32
	next int32
}

type avACEdge struct {
	ch  byte
	nxt int32
}

type avACNode struct {
	edges   []avACEdge
	fail    int32
	outHead int32
	outLink int32
}

type avAC struct {
	root      [256]int32
	nodes     []avACNode
	outs      []avACOut
	dense     []int32
	denseFold []int32
	outMask   []uint64
	fullMask  uint64
	pairOK    bool
	pairBits  []uint64
	pairHeads []uint16
	pairEnts  []avPairEnt
}

func avBuildAC(patterns [][]byte, ids []int32) *avAC {
	if len(patterns) == 0 {
		return nil
	}
	m := &avAC{}
	m.nodes = append(m.nodes, avACNode{outHead: -1, outLink: -1})
	added := 0
	for pi, pat := range patterns {
		if len(pat) == 0 {
			continue
		}
		id := int32(pi)
		if ids != nil {
			if pi >= len(ids) {
				continue
			}
			id = ids[pi]
		}
		node := int32(0)
		for _, c := range pat {
			if node == 0 {
				nxt := m.root[c]
				if nxt == 0 {
					nxt = m.newNode()
					m.root[c] = nxt
				}
				node = nxt
				continue
			}
			nxt := m.findChild(node, c)
			if nxt == 0 {
				nxt = m.newNode()
				m.nodes[node].edges = append(m.nodes[node].edges, avACEdge{ch: c, nxt: nxt})
			}
			node = nxt
		}
		h := m.nodes[node].outHead
		m.outs = append(m.outs, avACOut{id: id, next: h})
		m.nodes[node].outHead = int32(len(m.outs) - 1)
		added++
	}
	if added == 0 {
		return nil
	}
	m.buildFail()
	m.buildDense()
	m.buildPair(patterns, ids)
	return m
}

func (m *avAC) buildDense() {
	n := len(m.nodes)
	if n == 0 || n > 1024 {
		return
	}
	mask := make([]uint64, n)
	for v := 0; v < n; v++ {
		for idx := m.nodes[v].outHead; idx >= 0; idx = m.outs[idx].next {
			id := m.outs[idx].id
			if id >= 0 && id < 64 {
				bit := uint64(1) << uint(id)
				mask[v] |= bit
				m.fullMask |= bit
			}
		}
	}
	trans := make([]int32, n*256)
	for c := 0; c < 256; c++ {
		trans[c] = m.root[c]
	}
	queue := make([]int32, 0, n)
	for c := 0; c < 256; c++ {
		if ch := m.root[c]; ch != 0 {
			queue = append(queue, ch)
		}
	}
	for qi := 0; qi < len(queue); qi++ {
		v := queue[qi]
		f := m.nodes[v].fail
		mask[v] |= mask[f]
		row := int(v) << 8
		frow := int(f) << 8
		if f == 0 {
			for c := 0; c < 256; c++ {
				trans[row+c] = m.root[c]
			}
		} else {
			copy(trans[row:row+256], trans[frow:frow+256])
		}
		for _, e := range m.nodes[v].edges {
			trans[row+int(e.ch)] = e.nxt
			queue = append(queue, e.nxt)
		}
	}
	fold := make([]int32, n*256)
	for v := 0; v < n; v++ {
		row := v << 8
		for c := 0; c < 256; c++ {
			cc := byte(c)
			if cc >= 'A' && cc <= 'Z' {
				cc += 'a' - 'A'
			}
			fold[row+c] = trans[row+int(cc)]
		}
	}
	m.dense = trans
	m.denseFold = fold
	m.outMask = mask
}

func avBuildStringAC(terms []string) *avAC {
	if len(terms) == 0 {
		return nil
	}
	patterns := make([][]byte, len(terms))
	for i := range terms {
		patterns[i] = []byte(terms[i])
	}
	return avBuildAC(patterns, nil)
}

func (m *avAC) newNode() int32 {
	m.nodes = append(m.nodes, avACNode{outHead: -1, outLink: -1})
	return int32(len(m.nodes) - 1)
}

func (m *avAC) findChild(node int32, c byte) int32 {
	edges := m.nodes[node].edges
	for i := range edges {
		if edges[i].ch == c {
			return edges[i].nxt
		}
	}
	return 0
}

func (m *avAC) buildFail() {
	queue := make([]int32, 0, len(m.nodes))
	for c := 0; c < 256; c++ {
		ch := m.root[c]
		if ch == 0 {
			continue
		}
		m.nodes[ch].fail = 0
		m.nodes[ch].outLink = -1
		queue = append(queue, ch)
	}
	for qi := 0; qi < len(queue); qi++ {
		v := queue[qi]
		f := m.nodes[v].fail
		if m.nodes[f].outHead >= 0 {
			m.nodes[v].outLink = f
		} else {
			m.nodes[v].outLink = m.nodes[f].outLink
		}
		for _, e := range m.nodes[v].edges {
			fs := f
			var nxt int32
			for {
				if fs == 0 {
					nxt = m.root[e.ch]
					break
				}
				if c := m.findChild(fs, e.ch); c != 0 {
					nxt = c
					break
				}
				fs = m.nodes[fs].fail
			}
			m.nodes[e.nxt].fail = nxt
			queue = append(queue, e.nxt)
		}
	}
}

func (m *avAC) step(st int32, c byte) int32 {
	if st == 0 {
		return m.root[c]
	}
	for {
		if nxt := m.findChild(st, c); nxt != 0 {
			return nxt
		}
		st = m.nodes[st].fail
		if st == 0 {
			return m.root[c]
		}
	}
}

// feedSigHits scans new raw bytes (case-sensitive) and marks contains
// signature hits. The state is carried across streaming windows so each byte
// is visited once and patterns spanning chunk boundaries are still found.
func (m *avAC) feedSigHits(state *int32, data []byte, hits []bool) {
	if m == nil || len(data) == 0 || len(hits) == 0 {
		return
	}
	st := *state
	nodes := m.nodes
	outs := m.outs
	for i := 0; i < len(data); i++ {
		c := data[i]
		if st == 0 {
			ns := m.root[c]
			if ns == 0 {
				continue
			}
			st = ns
		} else {
			st = m.step(st, c)
		}
		if st == 0 {
			continue
		}
		node := &nodes[st]
		if node.outHead >= 0 || node.outLink >= 0 {
			for t := st; t >= 0; {
				for idx := nodes[t].outHead; idx >= 0; idx = outs[idx].next {
					id := outs[idx].id
					if id >= 0 && int(id) < len(hits) {
						hits[id] = true
					}
				}
				t = nodes[t].outLink
			}
		}
	}
	*state = st
}

// feedFlags scans new bytes with ASCII case folding and marks lowercase term
// flags (used for PE/PDF/ELF terms). State is carried across windows.
func (m *avAC) feedFlags(state *int32, data []byte, flags []bool) {
	if m == nil || len(data) == 0 || len(flags) == 0 {
		return
	}
	st := *state
	nodes := m.nodes
	outs := m.outs
	for i := 0; i < len(data); i++ {
		c := data[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if st == 0 {
			ns := m.root[c]
			if ns == 0 {
				continue
			}
			st = ns
		} else {
			st = m.step(st, c)
		}
		if st == 0 {
			continue
		}
		node := &nodes[st]
		if node.outHead >= 0 || node.outLink >= 0 {
			for t := st; t >= 0; {
				for idx := nodes[t].outHead; idx >= 0; idx = outs[idx].next {
					id := outs[idx].id
					if id >= 0 && int(id) < len(flags) {
						flags[id] = true
					}
				}
				t = nodes[t].outLink
			}
		}
	}
	*state = st
}

// scanLineMask scans one line from the root and returns the OR of all terminal
// bit IDs (0..63) seen anywhere in the line.
func (m *avAC) scanLineMask(data []byte, fold bool) uint64 {
	if m == nil || len(data) == 0 {
		return 0
	}
	if fold && m.pairOK {
		return m.scanPairMask(data)
	}
	if m.dense != nil {
		table := m.dense
		if fold {
			table = m.denseFold
		}
		st := int32(0)
		var mask uint64
		om := m.outMask
		full := m.fullMask
		for i := 0; i < len(data); i++ {
			st = table[int(st)<<8|int(data[i])]
			mask |= om[st]
			if mask == full {
				break
			}
		}
		return mask
	}
	st := int32(0)
	var mask uint64
	nodes := m.nodes
	outs := m.outs
	for i := 0; i < len(data); i++ {
		c := data[i]
		if fold && c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if st == 0 {
			ns := m.root[c]
			if ns == 0 {
				continue
			}
			st = ns
		} else {
			st = m.step(st, c)
		}
		if st == 0 {
			continue
		}
		node := &nodes[st]
		if node.outHead >= 0 || node.outLink >= 0 {
			for t := st; t >= 0; {
				for idx := nodes[t].outHead; idx >= 0; idx = outs[idx].next {
					id := outs[idx].id
					if id >= 0 && id < 64 {
						mask |= uint64(1) << uint(id)
					}
				}
				t = nodes[t].outLink
			}
		}
	}
	return mask
}

// Keyword prefilter bits. Rule indices occupy the low bits (fewer than 62
// contextual rules); the last two bits are special flags used by scripts.
const (
	avPrefilterBitDownload = 62
	avPrefilterBitHTTP     = 63
)

var (
	avHighAC          = avBuildStringAC(avHighBytes)
	avPDFAC           = avBuildStringAC(avPDFTerms)
	avELFAC           = avBuildStringAC(avELFterms)
	avRulePrefilterAC *avAC
)

func avInitRulePrefilter() {
	if len(avTextCmdRules) >= avPrefilterBitDownload {
		return
	}
	var patterns [][]byte
	var ids []int32
	add := func(kw string, bit int) {
		if kw == "" {
			return
		}
		patterns = append(patterns, []byte(kw))
		ids = append(ids, int32(bit))
	}
	for i := range avTextCmdRules {
		for _, kw := range avTextCmdRules[i].any {
			add(kw, i)
		}
	}
	for _, kw := range []string{
		"curl", "wget", "invoke-webrequest", "invoke-restmethod",
		"start-bitstransfer", "iwr", "net.webclient", "bitsadmin", "certutil",
	} {
		add(kw, avPrefilterBitDownload)
	}
	add("http", avPrefilterBitHTTP)
	avRulePrefilterAC = avBuildAC(patterns, ids)
}

// avContainsHTTP is a cheap ASCII case-insensitive "http" prefilter for the
// URL regex. A URL match always contains "http", so lines/windows without it
// skip the regexp entirely.
func avContainsHTTP(text []byte) bool {
	for i := 0; i+4 <= len(text); i++ {
		if text[i]|0x20 == 'h' && text[i+1]|0x20 == 't' && text[i+2]|0x20 == 't' && text[i+3]|0x20 == 'p' {
			return true
		}
	}
	return false
}

func init() {
	avInitRulePrefilter()
}
