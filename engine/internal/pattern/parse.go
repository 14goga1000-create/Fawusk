package pattern

// Character class as a 256-bit byte set (ASCII byte-oriented matcher; case
// folding is ASCII-only, matching the AV signature domain).
type charClass [4]uint64

func (c *charClass) set(b byte) {
	c[b>>6] |= uint64(1) << (b & 63)
}

func (c *charClass) has(b byte) bool {
	return c[b>>6]&(uint64(1)<<(b&63)) != 0
}

func (c *charClass) invert() {
	for i := range c {
		c[i] = ^c[i]
	}
}

func (c *charClass) foldASCII() {
	for ch := byte('a'); ch <= 'z'; ch++ {
		if c.has(ch) {
			c.set(ch - ('a' - 'A'))
		}
	}
	for ch := byte('A'); ch <= 'Z'; ch++ {
		if c.has(ch) {
			c.set(ch + ('a' - 'A'))
		}
	}
}

func charClassSingleton(b byte, fold bool) charClass {
	var c charClass
	c.set(b)
	if fold && b >= 'a' && b <= 'z' {
		c.set(b - ('a' - 'A'))
	} else if fold && b >= 'A' && b <= 'Z' {
		c.set(b + ('a' - 'A'))
	}
	return c
}

func classEscapeSet(e byte) charClass {
	var cc charClass
	switch e {
	case 'd', 'D':
		for b := byte('0'); b <= '9'; b++ {
			cc.set(b)
		}
	case 'w', 'W':
		for b := byte('0'); b <= '9'; b++ {
			cc.set(b)
		}
		for b := byte('a'); b <= 'z'; b++ {
			cc.set(b)
		}
		for b := byte('A'); b <= 'Z'; b++ {
			cc.set(b)
		}
		cc.set('_')
	case 's', 'S':
		cc.set('\t')
		cc.set('\n')
		cc.set('\f')
		cc.set('\r')
		cc.set(' ')
	}
	if e == 'D' || e == 'W' || e == 'S' {
		cc.invert()
	}
	return cc
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

type nodeKind uint8

const (
	nEmpty nodeKind = iota
	nClass
	nAnchor
	nConcat
	nAlt
	nRepeat
	nGroup
)

type anchorKind uint8

const (
	ancBeginText anchorKind = iota
	ancEndText
	ancBeginLine
	ancEndLine
	ancWordBoundary
	ancNotWordBoundary
)

type node struct {
	kind   nodeKind
	cls    charClass
	anchor anchorKind
	kids   []node
	sub    *node
	min    int
	max    int
}

const (
	flagI uint8 = 1 << iota
	flagS
	flagM
)

const (
	maxPatternLen  = 4096
	maxASTNodes    = 4096
	maxGroupDepth  = 128
	maxRepeatCount = 1000
)

type parser struct {
	pat   string
	pos   int
	flags uint8
	depth int
	nodes int
}

func (p *parser) errAt(offset int, msg string) error {
	return &Error{Offset: offset, Msg: msg}
}

func (p *parser) err(msg string) error {
	return &Error{Offset: p.pos, Msg: msg}
}

func (p *parser) addNode() error {
	p.nodes++
	if p.nodes > maxASTNodes {
		return p.err("pattern too complex")
	}
	return nil
}

func (p *parser) parseAlt() (node, error) {
	first, err := p.parseConcat()
	if err != nil {
		return node{}, err
	}
	var alts []node
	for p.pos < len(p.pat) && p.pat[p.pos] == '|' {
		p.pos++
		n, err := p.parseConcat()
		if err != nil {
			return node{}, err
		}
		if alts == nil {
			alts = []node{first}
		}
		alts = append(alts, n)
	}
	if alts == nil {
		return first, nil
	}
	if err := p.addNode(); err != nil {
		return node{}, err
	}
	return node{kind: nAlt, kids: alts}, nil
}

func (p *parser) parseConcat() (node, error) {
	var kids []node
	for p.pos < len(p.pat) {
		c := p.pat[p.pos]
		if c == '|' || c == ')' {
			break
		}
		n, ok, err := p.parseRepeat()
		if err != nil {
			return node{}, err
		}
		if ok {
			kids = append(kids, n)
		}
	}
	switch len(kids) {
	case 0:
		return node{kind: nEmpty}, nil
	case 1:
		return kids[0], nil
	}
	if err := p.addNode(); err != nil {
		return node{}, err
	}
	return node{kind: nConcat, kids: kids}, nil
}

func (p *parser) parseRepeat() (node, bool, error) {
	atom, ok, err := p.parseAtom()
	if err != nil || !ok {
		return node{}, false, err
	}
	if p.pos >= len(p.pat) {
		return atom, true, nil
	}
	c := p.pat[p.pos]
	if c != '*' && c != '+' && c != '?' && c != '{' {
		return atom, true, nil
	}
	minR, maxR := 0, 0
	switch c {
	case '*':
		minR, maxR = 0, -1
		p.pos++
	case '+':
		minR, maxR = 1, -1
		p.pos++
	case '?':
		minR, maxR = 0, 1
		p.pos++
	case '{':
		m, n, state := p.parseBraces()
		if state == 0 {
			// Not a valid {n}/{n,}/{n,m} repetition: treat '{' as a literal.
			return atom, true, nil
		}
		if state < 0 {
			return node{}, false, p.err("repetition count too large")
		}
		if m > n && n >= 0 {
			return node{}, false, p.err("invalid repetition count")
		}
		minR, maxR = m, n
	}
	if atom.kind == nAnchor {
		return node{}, false, p.err("invalid repetition of anchor")
	}
	// Greedy/lazy marker is semantically irrelevant for Match; accept it.
	if p.pos < len(p.pat) && p.pat[p.pos] == '?' {
		p.pos++
	}
	if p.pos < len(p.pat) {
		c2 := p.pat[p.pos]
		if c2 == '*' || c2 == '+' || c2 == '?' {
			return node{}, false, p.err("invalid nested repetition operator")
		}
		if c2 == '{' {
			if _, _, state := p.peekBraces(); state != 0 {
				return node{}, false, p.err("invalid nested repetition operator")
			}
		}
	}
	if err := p.addNode(); err != nil {
		return node{}, false, err
	}
	sub := atom
	return node{kind: nRepeat, sub: &sub, min: minR, max: maxR}, true, nil
}

func (p *parser) peekBraces() (int, int, int) {
	save := p.pos
	m, n, state := p.parseBraces()
	p.pos = save
	return m, n, state
}

// parseBraces parses {m}, {m,} or {m,n} starting at '{'. It returns state:
// 1 valid, 0 not a repetition (position restored), -1 valid syntax but the
// count exceeds maxRepeatCount.
func (p *parser) parseBraces() (int, int, int) {
	start := p.pos
	if start >= len(p.pat) || p.pat[start] != '{' {
		return 0, 0, 0
	}
	p.pos++
	m, ok, leadOK := p.parseDigits()
	if !ok || !leadOK {
		p.pos = start
		return 0, 0, 0
	}
	if p.pos >= len(p.pat) {
		p.pos = start
		return 0, 0, 0
	}
	if p.pat[p.pos] == '}' {
		p.pos++
		if m > maxRepeatCount {
			return 0, 0, -1
		}
		return m, m, 1
	}
	if p.pat[p.pos] != ',' {
		p.pos = start
		return 0, 0, 0
	}
	p.pos++
	if p.pos < len(p.pat) && p.pat[p.pos] == '}' {
		p.pos++
		if m > maxRepeatCount {
			return 0, 0, -1
		}
		return m, -1, 1
	}
	n, ok2, leadOK2 := p.parseDigits()
	if !ok2 || !leadOK2 || p.pos >= len(p.pat) || p.pat[p.pos] != '}' {
		p.pos = start
		return 0, 0, 0
	}
	p.pos++
	if m > maxRepeatCount || n > maxRepeatCount {
		return 0, 0, -1
	}
	return m, n, 1
}

func (p *parser) parseDigits() (int, bool, bool) {
	v := 0
	over := false
	digits := 0
	firstZero := p.pos < len(p.pat) && p.pat[p.pos] == '0'
	for p.pos < len(p.pat) {
		c := p.pat[p.pos]
		if c < '0' || c > '9' {
			break
		}
		digits++
		if !over {
			v = v*10 + int(c-'0')
			if v > maxRepeatCount+1 {
				over = true
				v = maxRepeatCount + 2
			}
		}
		p.pos++
	}
	if digits == 0 {
		return 0, false, false
	}
	if digits > 1 && firstZero {
		return 0, true, false
	}
	if over {
		return maxRepeatCount + 2, true, true
	}
	return v, true, true
}

func (p *parser) parseAtom() (node, bool, error) {
	if p.pos >= len(p.pat) {
		return node{}, false, p.err("unexpected end of pattern")
	}
	c := p.pat[p.pos]
	switch c {
	case '(':
		p.pos++
		return p.parseGroup()
	case '[':
		n, err := p.parseClass()
		return n, true, err
	case '.':
		p.pos++
		var cc charClass
		dotAll := p.flags&flagS != 0
		for i := 0; i < 256; i++ {
			if dotAll || byte(i) != '\n' {
				cc.set(byte(i))
			}
		}
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nClass, cls: cc}, true, nil
	case '^':
		p.pos++
		anc := ancBeginText
		if p.flags&flagM != 0 {
			anc = ancBeginLine
		}
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nAnchor, anchor: anc}, true, nil
	case '$':
		p.pos++
		anc := ancEndText
		if p.flags&flagM != 0 {
			anc = ancEndLine
		}
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nAnchor, anchor: anc}, true, nil
	case '\\':
		p.pos++
		return p.parseEscapeOutside()
	case '*', '+', '?':
		return node{}, false, p.err("missing argument to repetition operator")
	case '{':
		if _, _, st := p.peekBraces(); st != 0 {
			return node{}, false, p.err("missing argument to repetition operator")
		}
		p.pos++
		fold := p.flags&flagI != 0
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nClass, cls: charClassSingleton('{', fold)}, true, nil
	case ')':
		return node{}, false, p.err("unexpected )")
	default:
		p.pos++
		fold := p.flags&flagI != 0
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nClass, cls: charClassSingleton(c, fold)}, true, nil
	}
}

func (p *parser) parseGroup() (node, bool, error) {
	if p.pos < len(p.pat) && p.pat[p.pos] == '?' {
		p.pos++
		if p.pos >= len(p.pat) {
			return node{}, false, p.err("invalid or unsupported group syntax")
		}
		c := p.pat[p.pos]
		if c == ':' {
			p.pos++
			return p.parseGroupBody(p.flags)
		}
		if c == 'i' || c == 's' || c == 'm' || c == '-' {
			newFlags := p.flags
			neg := false
			for p.pos < len(p.pat) {
				fc := p.pat[p.pos]
				if fc == ':' {
					p.pos++
					return p.parseGroupBody(newFlags)
				}
				if fc == ')' {
					p.pos++
					p.flags = newFlags
					return node{}, false, nil
				}
				switch fc {
				case '-':
					neg = true
				case 'i':
					if neg {
						newFlags &^= flagI
					} else {
						newFlags |= flagI
					}
				case 's':
					if neg {
						newFlags &^= flagS
					} else {
						newFlags |= flagS
					}
				case 'm':
					if neg {
						newFlags &^= flagM
					} else {
						newFlags |= flagM
					}
				default:
					return node{}, false, p.err("unsupported group syntax")
				}
				p.pos++
			}
			return node{}, false, p.err("missing closing )")
		}
		return node{}, false, p.err("unsupported group syntax")
	}
	return p.parseGroupBody(p.flags)
}

func (p *parser) parseGroupBody(innerFlags uint8) (node, bool, error) {
	outer := p.flags
	p.flags = innerFlags
	p.depth++
	if p.depth > maxGroupDepth {
		p.depth--
		p.flags = outer
		return node{}, false, p.err("pattern nesting too deep")
	}
	n, err := p.parseAlt()
	p.depth--
	p.flags = outer
	if err != nil {
		return node{}, false, err
	}
	if p.pos >= len(p.pat) || p.pat[p.pos] != ')' {
		return node{}, false, p.err("missing closing )")
	}
	p.pos++
	sub := n
	return node{kind: nGroup, sub: &sub}, true, nil
}

func (p *parser) parseHex2() (byte, bool) {
	if p.pos+2 > len(p.pat) {
		return 0, false
	}
	hi, ok1 := hexVal(p.pat[p.pos])
	lo, ok2 := hexVal(p.pat[p.pos+1])
	if !ok1 || !ok2 {
		return 0, false
	}
	p.pos += 2
	return hi<<4 | lo, true
}

func (p *parser) parseEscapeOutside() (node, bool, error) {
	if p.pos >= len(p.pat) {
		return node{}, false, p.err("trailing backslash")
	}
	c := p.pat[p.pos]
	p.pos++
	switch c {
	case 'A':
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nAnchor, anchor: ancBeginText}, true, nil
	case 'z':
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nAnchor, anchor: ancEndText}, true, nil
	case 'b':
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nAnchor, anchor: ancWordBoundary}, true, nil
	case 'B':
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nAnchor, anchor: ancNotWordBoundary}, true, nil
	case 'd', 'D', 's', 'S', 'w', 'W':
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nClass, cls: classEscapeSet(c)}, true, nil
	case 'n', 'r', 't', 'f', 'v', 'a':
		var b byte
		switch c {
		case 'n':
			b = '\n'
		case 'r':
			b = '\r'
		case 't':
			b = '\t'
		case 'f':
			b = '\f'
		case 'v':
			b = '\v'
		case 'a':
			b = '\a'
		}
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nClass, cls: charClassSingleton(b, false)}, true, nil
	case 'x':
		b, ok := p.parseHex2()
		if !ok {
			return node{}, false, p.err("invalid hex escape")
		}
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nClass, cls: charClassSingleton(b, p.flags&flagI != 0)}, true, nil
	default:
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return node{}, false, p.err("unsupported escape sequence")
		}
		if err := p.addNode(); err != nil {
			return node{}, false, err
		}
		return node{kind: nClass, cls: charClassSingleton(c, false)}, true, nil
	}
}

func (p *parser) parseClass() (node, error) {
	startPos := p.pos
	p.pos++ // '['
	neg := false
	if p.pos < len(p.pat) && p.pat[p.pos] == '^' {
		neg = true
		p.pos++
	}
	var cc charClass
	first := true
	for {
		if p.pos >= len(p.pat) {
			return node{}, p.errAt(startPos, "missing closing ]")
		}
		if p.pat[p.pos] == ']' && !first {
			p.pos++
			break
		}
		first = false
		single, b, set, err := p.parseClassItem()
		if err != nil {
			return node{}, err
		}
		if single && p.pos+1 < len(p.pat) && p.pat[p.pos] == '-' && p.pat[p.pos+1] != ']' {
			p.pos++ // '-'
			s2, b2, _, err2 := p.parseClassItem()
			if err2 != nil {
				return node{}, err2
			}
			if !s2 {
				return node{}, p.err("invalid character class range")
			}
			if b > b2 {
				return node{}, p.err("invalid character class range")
			}
			for x := int(b); x <= int(b2); x++ {
				cc.set(byte(x))
			}
			continue
		}
		if single {
			cc.set(b)
		} else {
			for i := range set {
				cc[i] |= set[i]
			}
		}
	}
	if p.flags&flagI != 0 {
		cc.foldASCII()
	}
	if neg {
		cc.invert()
	}
	if err := p.addNode(); err != nil {
		return node{}, err
	}
	return node{kind: nClass, cls: cc}, nil
}

func (p *parser) parseClassItem() (bool, byte, charClass, error) {
	c := p.pat[p.pos]
	if c != '\\' {
		p.pos++
		return true, c, charClass{}, nil
	}
	p.pos++
	if p.pos >= len(p.pat) {
		return false, 0, charClass{}, p.err("trailing backslash in character class")
	}
	e := p.pat[p.pos]
	p.pos++
	switch e {
	case 'd', 'D', 's', 'S', 'w', 'W':
		return false, 0, classEscapeSet(e), nil
	case 'n':
		return true, '\n', charClass{}, nil
	case 'r':
		return true, '\r', charClass{}, nil
	case 't':
		return true, '\t', charClass{}, nil
	case 'f':
		return true, '\f', charClass{}, nil
	case 'v':
		return true, '\v', charClass{}, nil
	case 'a':
		return true, '\a', charClass{}, nil
	case 'x':
		b, ok := p.parseHex2()
		if !ok {
			return false, 0, charClass{}, p.err("invalid hex escape")
		}
		return true, b, charClass{}, nil
	default:
		if (e >= 'a' && e <= 'z') || (e >= 'A' && e <= 'Z') || (e >= '0' && e <= '9') {
			return false, 0, charClass{}, p.err("invalid escape sequence")
		}
		return true, e, charClass{}, nil
	}
}
