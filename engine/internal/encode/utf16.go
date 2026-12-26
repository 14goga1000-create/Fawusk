package encode

// UTF16LEEncode encodes a UTF-8 string as UTF-16LE bytes, as used by Office
// and 7z metadata. Invalid UTF-8 bytes in s are replaced with U+FFFD, one per
// bad byte, matching the conversion utf16.Encode([]rune(s)) in the standard
// library. The result always has even length and never includes a BOM.
func UTF16LEEncode(s string) []byte {
	if len(s) == 0 {
		return []byte{}
	}
	// Worst case is pure ASCII: one input byte expands to two output bytes.
	out := make([]byte, 0, 2*len(s))
	for i := 0; i < len(s); {
		r, size := utf8DecodeRuneStringAt(s, i)
		i += size
		if r <= 0xFFFF {
			out = append(out, byte(r), byte(r>>8))
			continue
		}
		r -= 0x10000
		hi := uint16(0xD800 + (r >> 10))
		lo := uint16(0xDC00 + (r & 0x3FF))
		out = append(out, byte(hi), byte(hi>>8), byte(lo), byte(lo>>8))
	}
	return out
}

// UTF16LEDecode decodes UTF-16LE bytes into a UTF-8 string. It is strict:
// an odd byte length, an unpaired high surrogate or an unpaired low surrogate
// yields an empty string and a *DecodeError. A leading BOM, if present, is
// preserved as U+FEFF.
func UTF16LEDecode(b []byte) (string, error) {
	if len(b)%2 != 0 {
		return "", &DecodeError{Pos: len(b) - 1, Msg: "utf16le: odd byte length"}
	}
	// A BMP rune takes up to 3 UTF-8 bytes for 2 UTF-16 bytes; surrogate
	// pairs take 4 UTF-8 bytes for 4 UTF-16 bytes.
	out := make([]byte, 0, len(b)/2*3)
	for i := 0; i < len(b); i += 2 {
		u := uint32(b[i]) | uint32(b[i+1])<<8
		var r rune
		switch {
		case u >= 0xD800 && u <= 0xDBFF:
			if i+3 >= len(b) {
				return "", &DecodeError{Pos: i, Msg: "utf16le: unpaired high surrogate"}
			}
			lo := uint32(b[i+2]) | uint32(b[i+3])<<8
			if lo < 0xDC00 || lo > 0xDFFF {
				return "", &DecodeError{Pos: i, Msg: "utf16le: unpaired high surrogate"}
			}
			r = rune(0x10000 + ((u - 0xD800) << 10) + (lo - 0xDC00))
			i += 2
		case u >= 0xDC00 && u <= 0xDFFF:
			return "", &DecodeError{Pos: i, Msg: "utf16le: unpaired low surrogate"}
		default:
			r = rune(u)
		}
		out = appendUTF8Rune(out, r)
	}
	return string(out), nil
}
