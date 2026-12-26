package json

const (
	// MaxDepth is the maximum nesting depth of arrays and objects accepted by
	// Parse, Encode and Equal. The root value sits at depth 0, so up to 256
	// nested containers are allowed; a 257th nested container is rejected at
	// the offset of its opening bracket or brace.
	MaxDepth = 256

	// MaxInputSize is the largest input in bytes accepted by Parse. Larger
	// inputs are rejected before any parsing work is done.
	MaxInputSize = 64 << 20
)

type parser struct {
	data []byte
	pos  int
}

// Parse parses exactly one JSON value from data using strict RFC 8259 syntax
// and returns it. Leading and trailing space, tab, CR and LF are allowed;
// any other trailing byte, a UTF-8 BOM, invalid UTF-8, invalid escapes, lone
// surrogates, malformed numbers, nesting deeper than MaxDepth or input
// longer than MaxInputSize are reported as a *SyntaxError carrying the byte
// offset in data where the problem was detected.
//
// Object members are returned in input order and duplicate keys are kept.
func Parse(data []byte) (Value, error) {
	if len(data) > MaxInputSize {
		return Value{}, &SyntaxError{Offset: 0, Msg: "json: input exceeds maximum size"}
	}
	p := parser{data: data}
	v, err := p.parseValue(0)
	if err != nil {
		return Value{}, err
	}
	p.skipSpace()
	if p.pos != len(p.data) {
		return Value{}, p.errAt(p.pos, "json: unexpected data after top-level value")
	}
	return v, nil
}

func (p *parser) errAt(off int, msg string) error {
	return &SyntaxError{Offset: off, Msg: msg}
}

func (p *parser) skipSpace() {
	for p.pos < len(p.data) {
		switch p.data[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *parser) parseValue(depth int) (Value, error) {
	p.skipSpace()
	if p.pos >= len(p.data) {
		return Value{}, p.errAt(p.pos, "json: unexpected end of input")
	}
	start := p.pos
	c := p.data[p.pos]
	switch c {
	case '{':
		return p.parseObject(depth, start)
	case '[':
		return p.parseArray(depth, start)
	case '"':
		s, err := p.parseString()
		if err != nil {
			return Value{}, err
		}
		return Value{Kind: String, Str: s}, nil
	case 't':
		return p.parseLiteral("true", Value{Kind: Bool, Bool: true})
	case 'f':
		return p.parseLiteral("false", Value{Kind: Bool, Bool: false})
	case 'n':
		return p.parseLiteral("null", Value{Kind: Null})
	default:
		if c == '-' || (c >= '0' && c <= '9') {
			return p.parseNumber()
		}
		return Value{}, p.errAt(start, "json: invalid character in value")
	}
}

func (p *parser) parseLiteral(want string, v Value) (Value, error) {
	for i := 0; i < len(want); i++ {
		if p.pos+i >= len(p.data) {
			return Value{}, p.errAt(len(p.data), "json: unexpected end of input")
		}
		if p.data[p.pos+i] != want[i] {
			return Value{}, p.errAt(p.pos+i, "json: invalid literal")
		}
	}
	p.pos += len(want)
	return v, nil
}

func (p *parser) parseObject(depth, start int) (Value, error) {
	if depth >= MaxDepth {
		return Value{}, p.errAt(start, "json: maximum nesting depth exceeded")
	}
	p.pos++ // skip '{'
	var obj []Member
	p.skipSpace()
	if p.pos >= len(p.data) {
		return Value{}, p.errAt(p.pos, "json: unexpected end of input")
	}
	if p.data[p.pos] == '}' {
		p.pos++
		return Value{Kind: Object, Obj: obj}, nil
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.data) {
			return Value{}, p.errAt(p.pos, "json: unexpected end of input")
		}
		if p.data[p.pos] != '"' {
			return Value{}, p.errAt(p.pos, "json: expected string key in object")
		}
		key, err := p.parseString()
		if err != nil {
			return Value{}, err
		}
		p.skipSpace()
		if p.pos >= len(p.data) {
			return Value{}, p.errAt(p.pos, "json: unexpected end of input")
		}
		if p.data[p.pos] != ':' {
			return Value{}, p.errAt(p.pos, "json: expected ':' after object key")
		}
		p.pos++
		val, err := p.parseValue(depth + 1)
		if err != nil {
			return Value{}, err
		}
		obj = append(obj, Member{Key: key, Val: val})
		p.skipSpace()
		if p.pos >= len(p.data) {
			return Value{}, p.errAt(p.pos, "json: unexpected end of input")
		}
		switch p.data[p.pos] {
		case ',':
			p.pos++
		case '}':
			p.pos++
			return Value{Kind: Object, Obj: obj}, nil
		default:
			return Value{}, p.errAt(p.pos, "json: expected ',' or '}' in object")
		}
	}
}

func (p *parser) parseArray(depth, start int) (Value, error) {
	if depth >= MaxDepth {
		return Value{}, p.errAt(start, "json: maximum nesting depth exceeded")
	}
	p.pos++ // skip '['
	var arr []Value
	p.skipSpace()
	if p.pos >= len(p.data) {
		return Value{}, p.errAt(p.pos, "json: unexpected end of input")
	}
	if p.data[p.pos] == ']' {
		p.pos++
		return Value{Kind: Array, Arr: arr}, nil
	}
	for {
		val, err := p.parseValue(depth + 1)
		if err != nil {
			return Value{}, err
		}
		arr = append(arr, val)
		p.skipSpace()
		if p.pos >= len(p.data) {
			return Value{}, p.errAt(p.pos, "json: unexpected end of input")
		}
		switch p.data[p.pos] {
		case ',':
			p.pos++
		case ']':
			p.pos++
			return Value{Kind: Array, Arr: arr}, nil
		default:
			return Value{}, p.errAt(p.pos, "json: expected ',' or ']' in array")
		}
	}
}

func (p *parser) parseString() (string, error) {
	start := p.pos
	p.pos++ // skip opening '"'
	out := make([]byte, 0, 16)
	for {
		if p.pos >= len(p.data) {
			return "", p.errAt(start, "json: unterminated string")
		}
		c := p.data[p.pos]
		if c == '"' {
			p.pos++
			return string(out), nil
		}
		if c == '\\' {
			escPos := p.pos
			p.pos++
			if p.pos >= len(p.data) {
				return "", p.errAt(p.pos, "json: unterminated escape sequence in string")
			}
			e := p.data[p.pos]
			p.pos++
			switch e {
			case '"':
				out = append(out, '"')
			case '\\':
				out = append(out, '\\')
			case '/':
				out = append(out, '/')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'u':
				u, err := p.parseHex4()
				if err != nil {
					return "", err
				}
				if u >= 0xD800 && u <= 0xDBFF {
					if p.pos+2 > len(p.data) || p.data[p.pos] != '\\' || p.data[p.pos+1] != 'u' {
						return "", p.errAt(escPos, "json: unpaired high surrogate in string")
					}
					p.pos += 2
					lo, err := p.parseHex4()
					if err != nil {
						return "", err
					}
					if lo < 0xDC00 || lo > 0xDFFF {
						return "", p.errAt(escPos, "json: unpaired high surrogate in string")
					}
					r := 0x10000 + (u-0xD800)<<10 + (lo - 0xDC00)
					out = appendRuneUTF8(out, rune(r))
				} else if u >= 0xDC00 && u <= 0xDFFF {
					return "", p.errAt(escPos, "json: unpaired low surrogate in string")
				} else {
					out = appendRuneUTF8(out, rune(u))
				}
			default:
				return "", p.errAt(escPos, "json: invalid escape sequence in string")
			}
			continue
		}
		if c < 0x20 {
			return "", p.errAt(p.pos, "json: control character in string")
		}
		if c < 0x80 {
			out = append(out, c)
			p.pos++
			continue
		}
		_, size, ok := decodeUTF8BytesAt(p.data, p.pos)
		if !ok {
			return "", p.errAt(p.pos, "json: invalid UTF-8 in string")
		}
		out = append(out, p.data[p.pos:p.pos+size]...)
		p.pos += size
	}
}

func (p *parser) parseHex4() (uint32, error) {
	if p.pos+4 > len(p.data) {
		return 0, p.errAt(len(p.data), "json: incomplete \\u escape in string")
	}
	var v uint32
	for i := 0; i < 4; i++ {
		d := hexVal(p.data[p.pos+i])
		if d < 0 {
			return 0, p.errAt(p.pos+i, "json: invalid \\u escape in string")
		}
		v = v<<4 | uint32(d)
	}
	p.pos += 4
	return v, nil
}

func (p *parser) parseNumber() (Value, error) {
	start := p.pos
	// Optional minus sign.
	if p.data[p.pos] == '-' {
		p.pos++
		if p.pos >= len(p.data) {
			return Value{}, p.errAt(p.pos, "json: unexpected end of input in number")
		}
	}
	// Integer part: "0" or [1-9][0-9]*.
	c := p.data[p.pos]
	if c == '0' {
		p.pos++
		if p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '9' {
			return Value{}, p.errAt(p.pos, "json: leading zero in number")
		}
	} else if c >= '1' && c <= '9' {
		p.pos++
		for p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '9' {
			p.pos++
		}
	} else {
		return Value{}, p.errAt(p.pos, "json: invalid number")
	}
	// Optional fraction: "." [0-9]+.
	if p.pos < len(p.data) && p.data[p.pos] == '.' {
		p.pos++
		if p.pos >= len(p.data) || p.data[p.pos] < '0' || p.data[p.pos] > '9' {
			return Value{}, p.errAt(p.pos, "json: expected digit after decimal point")
		}
		for p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '9' {
			p.pos++
		}
	}
	// Optional exponent: [eE] [+-]? [0-9]+.
	if p.pos < len(p.data) && (p.data[p.pos] == 'e' || p.data[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.data) && (p.data[p.pos] == '+' || p.data[p.pos] == '-') {
			p.pos++
		}
		if p.pos >= len(p.data) || p.data[p.pos] < '0' || p.data[p.pos] > '9' {
			return Value{}, p.errAt(p.pos, "json: expected digit in exponent")
		}
		for p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '9' {
			p.pos++
		}
	}
	return Value{Kind: Number, Num: string(p.data[start:p.pos])}, nil
}

// hexVal returns the value of an ASCII hex digit, or -1.
func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	default:
		return -1
	}
}

// validNumberLiteral reports whether s matches the RFC 8259 number grammar
// exactly, with no sign other than a leading '-', no leading plus, no
// leading zeros, and at least one digit in the fraction and exponent parts.
func validNumberLiteral(s string) bool {
	i := 0
	if i < len(s) && s[i] == '-' {
		i++
	}
	if i >= len(s) {
		return false
	}
	if s[i] == '0' {
		i++
	} else if s[i] >= '1' && s[i] <= '9' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	} else {
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == start {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == start {
			return false
		}
	}
	return i == len(s)
}
