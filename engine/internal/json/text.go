package json

// decodeUTF8Core validates and decodes the UTF-8 sequence that starts with b0.
// avail is the number of bytes available at the current position (capped at
// 4) and b1..b3 are the following bytes, zero when not available. It returns
// ok=false for any invalid sequence: bad lead byte, truncated or invalid
// continuation, overlong encoding, UTF-16 surrogate code point, or a code
// point above U+10FFFF.
func decodeUTF8Core(b0, b1, b2, b3 byte, avail int) (r rune, size int, ok bool) {
	if b0 < 0x80 {
		return rune(b0), 1, true
	}
	var need int
	switch {
	case b0&0xE0 == 0xC0:
		need, r = 2, rune(b0&0x1F)
	case b0&0xF0 == 0xE0:
		need, r = 3, rune(b0&0x0F)
	case b0&0xF8 == 0xF0:
		need, r = 4, rune(b0&0x07)
	default:
		return 0, 0, false
	}
	if avail < need {
		return 0, 0, false
	}
	var cont [3]byte
	cont[0], cont[1], cont[2] = b1, b2, b3
	for i := 1; i < need; i++ {
		c := cont[i-1]
		if c&0xC0 != 0x80 {
			return 0, 0, false
		}
		r = r<<6 | rune(c&0x3F)
	}
	switch need {
	case 2:
		if r < 0x80 {
			return 0, 0, false
		}
	case 3:
		if r < 0x800 || (r >= 0xD800 && r <= 0xDFFF) {
			return 0, 0, false
		}
	case 4:
		if r < 0x10000 || r > 0x10FFFF {
			return 0, 0, false
		}
	}
	return r, need, true
}

// decodeUTF8BytesAt decodes one UTF-8 sequence from p[pos:].
func decodeUTF8BytesAt(p []byte, pos int) (r rune, size int, ok bool) {
	avail := len(p) - pos
	if avail > 4 {
		avail = 4
	}
	var b1, b2, b3 byte
	if avail > 1 {
		b1 = p[pos+1]
	}
	if avail > 2 {
		b2 = p[pos+2]
	}
	if avail > 3 {
		b3 = p[pos+3]
	}
	return decodeUTF8Core(p[pos], b1, b2, b3, avail)
}

// decodeUTF8StringAt decodes one UTF-8 sequence from s[pos:].
func decodeUTF8StringAt(s string, pos int) (r rune, size int, ok bool) {
	avail := len(s) - pos
	if avail > 4 {
		avail = 4
	}
	var b1, b2, b3 byte
	if avail > 1 {
		b1 = s[pos+1]
	}
	if avail > 2 {
		b2 = s[pos+2]
	}
	if avail > 3 {
		b3 = s[pos+3]
	}
	return decodeUTF8Core(s[pos], b1, b2, b3, avail)
}

// appendRuneUTF8 appends the UTF-8 encoding of the valid scalar value r to
// dst. Surrogates and out-of-range values are replaced with U+FFFD.
func appendRuneUTF8(dst []byte, r rune) []byte {
	if r < 0 || r > 0x10FFFF || (r >= 0xD800 && r <= 0xDFFF) {
		r = 0xFFFD
	}
	switch {
	case r < 0x80:
		return append(dst, byte(r))
	case r < 0x800:
		return append(dst, byte(0xC0|r>>6), byte(0x80|r&0x3F))
	case r < 0x10000:
		return append(dst, byte(0xE0|r>>12), byte(0x80|r>>6&0x3F), byte(0x80|r&0x3F))
	default:
		return append(dst, byte(0xF0|r>>18), byte(0x80|r>>12&0x3F), byte(0x80|r>>6&0x3F), byte(0x80|r&0x3F))
	}
}
