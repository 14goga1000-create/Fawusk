package strconvx

type numErr string

func (e numErr) Error() string { return string(e) }

// ErrSyntax and ErrRange mirror the sentinel categories of strconv without
// importing it; callers only need errors.Is-style checks or non-nil errors.
var ErrSyntax error = numErr("invalid syntax")
var ErrRange error = numErr("value out of range")

// NumError records a parse failure.
type NumError struct {
	Func string
	Num  string
	Err  error
}

func (e *NumError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Err == ErrRange {
		return "strconv." + e.Func + ": parsing " + Quote(e.Num) + ": value out of range"
	}
	return "strconv." + e.Func + ": parsing " + Quote(e.Num) + ": invalid syntax"
}

func (e *NumError) Unwrap() error { return e.Err }

// Quote returns a double-quoted Go-like string literal for error display.
func Quote(s string) string {
	const hex = "0123456789abcdef"
	buf := make([]byte, 0, len(s)+2)
	buf = append(buf, '"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\', '"':
			buf = append(buf, '\\', c)
		case '\n':
			buf = append(buf, '\\', 'n')
		case '\r':
			buf = append(buf, '\\', 'r')
		case '\t':
			buf = append(buf, '\\', 't')
		default:
			if c >= 0x20 && c < 0x7f {
				buf = append(buf, c)
			} else {
				buf = append(buf, '\\', 'x', hex[c>>4], hex[c&0xF])
			}
		}
	}
	buf = append(buf, '"')
	return string(buf)
}

func ParseUint(s string, base int, bitSize int) (uint64, error) {
	return parseUint(s, base, bitSize, "ParseUint")
}

func ParseInt(s string, base int, bitSize int) (int64, error) {
	return parseInt(s, base, bitSize, "ParseInt")
}

func Atoi(s string) (int, error) {
	v, err := parseInt(s, 10, 0, "Atoi")
	if err != nil {
		return 0, err
	}
	return int(v), nil
}

func bitSizeValue(bitSize int, signed bool) (bits uint, isInt bool) {
	switch bitSize {
	case 0:
		return 64, true
	case 8, 16, 32, 64:
		return uint(bitSize), bitSize == 64 && signed
	}
	return 0, false
}

func parseUint(s string, base int, bitSize int, fn string) (uint64, error) {
	orig := s
	if s == "" {
		return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
	}
	if base != 0 && (base < 2 || base > 36) {
		return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
	}
	underOK := false
	prefixUnderscore := false
	hadBasePrefix := false
	if base == 0 {
		base = 10
		underOK = true
		if s == "0" {
			return 0, nil
		}
		prefix := ""
		if len(s) >= 2 {
			prefix = s[:2]
		}
		if prefix == "0x" || prefix == "0X" {
			base = 16
			s = s[2:]
			hadBasePrefix = true
		} else if prefix == "0b" || prefix == "0B" {
			base = 2
			s = s[2:]
			hadBasePrefix = true
		} else if prefix == "0o" || prefix == "0O" {
			base = 8
			s = s[2:]
			hadBasePrefix = true
		} else if len(s) >= 1 && s[0] == '0' {
			base = 8
			s = s[1:]
			hadBasePrefix = true
		}
		if s == "" {
			return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
		}
		if hadBasePrefix && s[0] == '_' {
			s = s[1:]
			prefixUnderscore = true
		}
	}
	bits, _ := bitSizeValue(bitSize, false)
	if bits == 0 {
		return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
	}
	var cutoff, maxVal uint64
	if bits == 64 {
		maxVal = ^uint64(0)
		cutoff = maxVal/uint64(base) + 1
	} else {
		maxVal = 1<<bits - 1
		cutoff = maxVal/uint64(base) + 1
	}
	var v uint64
	digits := 0
	sawUnderscore := prefixUnderscore
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' && underOK {
			if sawUnderscore || digits == 0 {
				return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
			}
			sawUnderscore = true
			continue
		}
		var d byte
		switch {
		case c >= '0' && c <= '9':
			d = c - '0'
		case c >= 'a' && c <= 'z':
			d = c - 'a' + 10
		case c >= 'A' && c <= 'Z':
			d = c - 'A' + 10
		default:
			return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
		}
		if int(d) >= base {
			return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
		}
		digits++
		if v >= cutoff {
			return 0, &NumError{Func: fn, Num: orig, Err: ErrRange}
		}
		v *= uint64(base)
		if v > maxVal-uint64(d) {
			return 0, &NumError{Func: fn, Num: orig, Err: ErrRange}
		}
		v += uint64(d)
		sawUnderscore = false
	}
	if digits == 0 || sawUnderscore {
		return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
	}
	return v, nil
}

func parseInt(s string, base int, bitSize int, fn string) (int64, error) {
	orig := s
	if s == "" {
		return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
	}
	if bitSize != 0 && bitSize != 8 && bitSize != 16 && bitSize != 32 && bitSize != 64 {
		return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
	}
	if base != 0 && (base < 2 || base > 36) {
		return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
	}
	neg := false
	if s[0] == '+' {
		s = s[1:]
	} else if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	if s == "" {
		return 0, &NumError{Func: fn, Num: orig, Err: ErrSyntax}
	}
	// Parse magnitude with uint64; bounds depend on sign and bitSize.
	bits := uint(64)
	if bitSize != 0 {
		bits = uint(bitSize)
	}
	maxU := uint64(1) << 63
	if bits < 64 {
		maxU = uint64(1) << (bits - 1)
	}
	limit := maxU - 1
	if neg {
		limit = maxU
	}
	// Reuse parseUint by bounding to unsigned 64-bit, then range-check.
	v, err := parseUint(s, base, 64, fn)
	if err != nil {
		return 0, errWithNum(err, fn, orig)
	}
	if v > limit {
		return 0, &NumError{Func: fn, Num: orig, Err: ErrRange}
	}
	if neg {
		if bits == 64 && v == 1<<63 {
			return -1 << 63, nil
		}
		return -int64(v), nil
	}
	return int64(v), nil
}

func errWithNum(err error, fn, orig string) error {
	if ne, ok := err.(*NumError); ok {
		return &NumError{Func: fn, Num: orig, Err: ne.Err}
	}
	return err
}
