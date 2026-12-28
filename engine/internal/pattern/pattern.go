// Package pattern implements a small bounded linear-time regular expression
// matcher (Thompson-style NFA simulation, O(len(data)*states)) with zero Go
// imports. It is the engine v1.0 replacement for regexp in AV signature
// matching.
//
// Supported syntax: literals and escapes (\n \r \t \f \v \a \xNN, escaped
// punctuation), character classes [abc] [^a-z] [a-z0-9_-] with \d \D \s \S
// \w \W, dot, alternation |, groups (...) (?:...), quantifiers * + ? {m}
// {m,} {m,n} with an optional lazy marker, anchors ^ $ \A \z \b \B, and
// inline flags (?ims) / (?ims:...) / (?-ims). Backreferences, lookaround,
// atomic groups, conditionals and named groups are rejected at compile time.
//
// Matching is byte-oriented (0..255) with ASCII case folding for flag i.
// Limits: pattern length <= 4096 bytes, AST nodes <= 4096, group depth <= 128,
// repetition count <= 1000, NFA states <= 8192. A Regexp is immutable after
// Compile and safe for concurrent use.
package pattern

import "sync"

type matchScratch struct {
	seen  []uint32
	cur   []int32
	next  []int32
	stack []int32
}

var matchScratchPool = sync.Pool{New: func() any { return &matchScratch{} }}

// Regexp is a compiled bounded regular expression.
type Regexp struct {
	prog   []inst
	start  int32
	expr   string
	lead   charClass
	leadOK bool
}

// Compile parses and compiles expr into a Regexp.
func Compile(expr string) (*Regexp, error) {
	if len(expr) > maxPatternLen {
		return nil, &Error{Offset: maxPatternLen, Msg: "pattern too long"}
	}
	p := &parser{pat: expr}
	ast, err := p.parseAlt()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.pat) {
		return nil, p.err("unexpected )")
	}
	c := &compiler{prog: make([]inst, 0, 16)}
	fr, err := c.compile(ast)
	if err != nil {
		return nil, err
	}
	mi, err := c.add(inst{op: opMatch})
	if err != nil {
		return nil, err
	}
	c.patch(fr.outs, mi)
	r := &Regexp{prog: c.prog, start: fr.start, expr: expr}
	r.buildLead()
	return r, nil
}

// MustCompile is like Compile but panics if expr cannot be compiled.
func MustCompile(expr string) *Regexp {
	re, err := Compile(expr)
	if err != nil {
		panic(err.Error())
	}
	return re
}

// Match reports whether the expression matches any substring of data.
func (r *Regexp) Match(data []byte) bool {
	if r == nil || len(r.prog) == 0 {
		return false
	}
	prog := r.prog
	n := len(prog)
	s := matchScratchPool.Get().(*matchScratch)
	if cap(s.seen) < n {
		s.seen = make([]uint32, n)
	} else {
		s.seen = s.seen[:n]
		clear(s.seen)
	}
	s.cur = s.cur[:0]
	s.next = s.next[:0]
	s.stack = s.stack[:0]
	seen, cur, next, stack := s.seen, s.cur, s.next, s.stack
	defer func() {
		s.cur = cur
		s.next = next
		s.stack = stack
		matchScratchPool.Put(s)
	}()
	gen := nextGen(seen, 0)
	for pos := 0; ; pos++ {
		var matched bool
		if !r.leadOK || (pos < len(data) && r.lead.has(data[pos])) {
			stack = stack[:0]
			stack, matched = addThread(prog, &cur, r.start, pos, data, seen, gen, stack)
			if matched {
				return true
			}
		}
		if pos >= len(data) {
			return false
		}
		c := data[pos]
		gen = nextGen(seen, gen)
		next = next[:0]
		for _, pc := range cur {
			in := &prog[pc]
			if in.op != opChar || !in.cls.has(c) {
				continue
			}
			stack = stack[:0]
			stack, matched = addThread(prog, &next, in.out, pos+1, data, seen, gen, stack)
			if matched {
				return true
			}
		}
		cur, next = next, cur
	}
}

// MatchString reports whether the expression matches any substring of s.
func (r *Regexp) MatchString(s string) bool {
	return r.Match([]byte(s))
}

// String returns the source pattern.
func (r *Regexp) String() string {
	if r == nil {
		return ""
	}
	return r.expr
}

// NumStates returns the number of NFA instructions in the compiled program.
func (r *Regexp) NumStates() int {
	if r == nil {
		return 0
	}
	return len(r.prog)
}
