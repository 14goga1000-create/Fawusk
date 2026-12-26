package encode

const (
	utf8RuneError rune = 0xFFFD
	utf8RuneSelf  byte = 0x80
	utf8MaxRune   rune = 0x10FFFF
)

// UTF8DecodeRune decodes the first UTF-8 sequence in p with the same
// semantics as unicode/utf8.DecodeRune:
//
//   - p is empty: returns (U+FFFD, 0).
//   - p starts with a valid encoding: returns the rune and its byte width.
//   - p starts with an invalid or truncated sequence: returns (U+FFFD, 1).
//
// Overlong encodings, UTF-16 surrogate halves and code points above U+10FFFF
// are rejected.
func UTF8DecodeRune(p []byte) (rune, int) {
	n := len(p)
	if n == 0 {
		return utf8RuneError, 0
	}
	var b1, b2, b3 byte
	if n > 1 {
		b1 = p[1]
	}
	if n > 2 {
		b2 = p[2]
	}
	if n > 3 {
		b3 = p[3]
		n = 4
	}
	return utf8DecodeCore(p[0], b1, b2, b3, n)
}

// utf8DecodeRuneStringAt decodes the first UTF-8 sequence of s starting at
// index i, returning the rune and its byte width. s[i:] must be non-empty.
func utf8DecodeRuneStringAt(s string, i int) (rune, int) {
	n := len(s) - i
	if n == 0 {
		return utf8RuneError, 0
	}
	var b1, b2, b3 byte
	if n > 1 {
		b1 = s[i+1]
	}
	if n > 2 {
		b2 = s[i+2]
	}
	if n > 3 {
		b3 = s[i+3]
		n = 4
	}
	return utf8DecodeCore(s[i], b1, b2, b3, n)
}

// utf8DecodeCore decodes a rune from the leading byte b0 and up to three
// following bytes b1..b3, of which n are available (n >= 1).
func utf8DecodeCore(b0, b1, b2, b3 byte, n int) (rune, int) {
	if b0 < utf8RuneSelf {
		return rune(b0), 1
	}
	var need int
	var r rune
	switch {
	case b0&0xE0 == 0xC0:
		need, r = 2, rune(b0&0x1F)
	case b0&0xF0 == 0xE0:
		need, r = 3, rune(b0&0x0F)
	case b0&0xF8 == 0xF0:
		need, r = 4, rune(b0&0x07)
	default:
		return utf8RuneError, 1
	}
	if n < need {
		return utf8RuneError, 1
	}
	var cont [3]byte
	cont[0], cont[1], cont[2] = b1, b2, b3
	for i := 1; i < need; i++ {
		c := cont[i-1]
		if c&0xC0 != 0x80 {
			return utf8RuneError, 1
		}
		r = r<<6 | rune(c&0x3F)
	}
	// Reject overlong encodings, surrogate halves and out-of-range runes.
	switch need {
	case 2:
		if r < 0x80 {
			return utf8RuneError, 1
		}
	case 3:
		if r < 0x800 || (r >= 0xD800 && r <= 0xDFFF) {
			return utf8RuneError, 1
		}
	case 4:
		if r < 0x10000 || r > utf8MaxRune {
			return utf8RuneError, 1
		}
	}
	return r, need
}

// ValidUTF8 reports whether p consists entirely of valid UTF-8 sequences.
func ValidUTF8(p []byte) bool {
	for i := 0; i < len(p); {
		if p[i] < utf8RuneSelf {
			i++
			continue
		}
		r, size := UTF8DecodeRune(p[i:])
		if r == utf8RuneError && size == 1 {
			return false
		}
		i += size
	}
	return true
}

// UTF8RuneCount returns the number of runes in p. Each byte that is not part
// of a valid UTF-8 sequence counts as one rune, matching unicode/utf8.RuneCount.
func UTF8RuneCount(p []byte) int {
	n := 0
	for i := 0; i < len(p); {
		if p[i] < utf8RuneSelf {
			i++
			n++
			continue
		}
		_, size := UTF8DecodeRune(p[i:])
		i += size
		n++
	}
	return n
}

// appendUTF8Rune appends the UTF-8 encoding of r to dst. r must be a valid
// Unicode scalar value (not a surrogate half and not above U+10FFFF);
// invalid values are encoded as U+FFFD.
func appendUTF8Rune(dst []byte, r rune) []byte {
	if r < 0 || r > utf8MaxRune || (r >= 0xD800 && r <= 0xDFFF) {
		r = utf8RuneError
	}
	switch {
	case r < 0x80:
		return append(dst, byte(r))
	case r < 0x800:
		return append(dst, byte(0xC0|r>>6), byte(0x80|r&0x3F))
	case r < 0x10000:
		return append(dst, byte(0xE0|r>>12), byte(0x80|r>>6&0x3F), byte(0x80|r&0x3F))
	}
	return append(dst,
		byte(0xF0|r>>18), byte(0x80|r>>12&0x3F), byte(0x80|r>>6&0x3F), byte(0x80|r&0x3F))
}
