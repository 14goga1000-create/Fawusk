package unicodepoint

// RuneError is the Unicode replacement character U+FFFD.
const RuneError rune = 0xFFFD

// MaxRune is the maximum valid Unicode code point.
const MaxRune rune = 0x10FFFF

func AppendRune(dst []byte, r rune) []byte {
	if r < 0 || r > MaxRune || (r >= 0xD800 && r <= 0xDFFF) {
		r = RuneError
	}
	switch {
	case r < 0x80:
		return append(dst, byte(r))
	case r < 0x800:
		return append(dst, byte(0xC0|(r>>6)), byte(0x80|(r&0x3F)))
	case r < 0x10000:
		return append(dst, byte(0xE0|(r>>12)), byte(0x80|((r>>6)&0x3F)), byte(0x80|(r&0x3F)))
	default:
		return append(dst, byte(0xF0|(r>>18)), byte(0x80|((r>>12)&0x3F)), byte(0x80|((r>>6)&0x3F)), byte(0x80|(r&0x3F)))
	}
}

func RuneLen(r rune) int {
	switch {
	case r < 0 || r > MaxRune || (r >= 0xD800 && r <= 0xDFFF):
		return -1
	case r < 0x80:
		return 1
	case r < 0x800:
		return 2
	case r < 0x10000:
		return 3
	default:
		return 4
	}
}

func EncodeRune(p []byte, r rune) int {
	if r < 0 || r > MaxRune || (r >= 0xD800 && r <= 0xDFFF) {
		r = RuneError
	}
	switch {
	case r < 0x80:
		if len(p) < 1 {
			return 0
		}
		p[0] = byte(r)
		return 1
	case r < 0x800:
		if len(p) < 2 {
			return 0
		}
		p[0] = byte(0xC0 | (r >> 6))
		p[1] = byte(0x80 | (r & 0x3F))
		return 2
	case r < 0x10000:
		if len(p) < 3 {
			return 0
		}
		p[0] = byte(0xE0 | (r >> 12))
		p[1] = byte(0x80 | ((r >> 6) & 0x3F))
		p[2] = byte(0x80 | (r & 0x3F))
		return 3
	default:
		if len(p) < 4 {
			return 0
		}
		p[0] = byte(0xF0 | (r >> 18))
		p[1] = byte(0x80 | ((r >> 12) & 0x3F))
		p[2] = byte(0x80 | ((r >> 6) & 0x3F))
		p[3] = byte(0x80 | (r & 0x3F))
		return 4
	}
}

func DecodeRune(p []byte) (rune, int) {
	if len(p) == 0 {
		return RuneError, 0
	}
	b0 := p[0]
	if b0 < 0x80 {
		return rune(b0), 1
	}
	if b0 < 0xC2 {
		return RuneError, 1
	}
	if b0 < 0xE0 {
		if len(p) < 2 || p[1]&0xC0 != 0x80 {
			return RuneError, 1
		}
		return rune(b0&0x1F)<<6 | rune(p[1]&0x3F), 2
	}
	if b0 < 0xF0 {
		if len(p) < 3 || p[1]&0xC0 != 0x80 || p[2]&0xC0 != 0x80 {
			return RuneError, 1
		}
		if b0 == 0xE0 && p[1] < 0xA0 {
			return RuneError, 1
		}
		if b0 == 0xED && p[1] >= 0xA0 {
			return RuneError, 1
		}
		return rune(b0&0x0F)<<12 | rune(p[1]&0x3F)<<6 | rune(p[2]&0x3F), 3
	}
	if b0 <= 0xF4 {
		if len(p) < 4 || p[1]&0xC0 != 0x80 || p[2]&0xC0 != 0x80 || p[3]&0xC0 != 0x80 {
			return RuneError, 1
		}
		if b0 == 0xF0 && p[1] < 0x90 {
			return RuneError, 1
		}
		if b0 == 0xF4 && p[1] >= 0x90 {
			return RuneError, 1
		}
		return rune(b0&0x07)<<18 | rune(p[1]&0x3F)<<12 | rune(p[2]&0x3F)<<6 | rune(p[3]&0x3F), 4
	}
	return RuneError, 1
}

func Valid(p []byte) bool {
	for len(p) > 0 {
		if p[0] < 0x80 {
			p = p[1:]
			continue
		}
		r, n := DecodeRune(p)
		if r == RuneError && n == 1 {
			return false
		}
		p = p[n:]
	}
	return true
}

func RuneCount(p []byte) int {
	count := 0
	for len(p) > 0 {
		if p[0] < 0x80 {
			p = p[1:]
			count++
			continue
		}
		_, n := DecodeRune(p)
		p = p[n:]
		count++
	}
	return count
}

func DecodeUTF16(units []uint16) []rune {
	out := make([]rune, 0, len(units))
	for i := 0; i < len(units); i++ {
		u := units[i]
		if u >= 0xD800 && u <= 0xDBFF {
			if i+1 < len(units) {
				u2 := units[i+1]
				if u2 >= 0xDC00 && u2 <= 0xDFFF {
					out = append(out, 0x10000+(rune(u)-0xD800)<<10+(rune(u2)-0xDC00))
					i++
					continue
				}
			}
			out = append(out, RuneError)
			continue
		}
		if u >= 0xDC00 && u <= 0xDFFF {
			out = append(out, RuneError)
			continue
		}
		out = append(out, rune(u))
	}
	return out
}

func EncodeUTF16(rs []rune) []uint16 {
	out := make([]uint16, 0, len(rs))
	for _, r := range rs {
		if r < 0 || r > MaxRune || (r >= 0xD800 && r <= 0xDFFF) {
			r = RuneError
		}
		if r <= 0xFFFF {
			out = append(out, uint16(r))
			continue
		}
		r -= 0x10000
		out = append(out, uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF)))
	}
	return out
}
