package encode

const hexAlphabet = "0123456789abcdef"

// hexNibble returns the value of an ASCII hex digit. It accepts both lower
// and upper case letters and returns -1 for any other byte.
func hexNibble(c byte) int {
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

// AppendHexEncode appends the lower-case hexadecimal encoding of src to dst.
func AppendHexEncode(dst, src []byte) []byte {
	n := len(src)
	if cap(dst)-len(dst) < 2*n {
		grown := make([]byte, len(dst), len(dst)+2*n)
		copy(grown, dst)
		dst = grown
	}
	out := dst[:len(dst)+2*n]
	di := len(dst)
	for _, v := range src {
		out[di] = hexAlphabet[v>>4]
		out[di+1] = hexAlphabet[v&0x0f]
		di += 2
	}
	return out
}

// HexEncode returns the lower-case hexadecimal encoding of src (two
// characters per byte).
func HexEncode(src []byte) string {
	out := make([]byte, 2*len(src))
	for i, v := range src {
		out[2*i] = hexAlphabet[v>>4]
		out[2*i+1] = hexAlphabet[v&0x0f]
	}
	return string(out)
}

// AppendHexDecode decodes hexadecimal text (either case) and appends the
// result to dst. An odd length or a non-hex character yields a nil slice and a
// *DecodeError.
func AppendHexDecode(dst []byte, s string) ([]byte, error) {
	n := len(s)
	if n%2 != 0 {
		return nil, &DecodeError{Pos: n - 1, Msg: "hex: odd input length"}
	}
	outLen := n / 2
	if cap(dst)-len(dst) < outLen {
		grown := make([]byte, len(dst), len(dst)+outLen)
		copy(grown, dst)
		dst = grown
	}
	start := len(dst)
	out := dst[:start+outLen]
	di := start
	for i := 0; i < n; i += 2 {
		hi := hexNibble(s[i])
		if hi < 0 {
			return nil, &DecodeError{Pos: i, Msg: "hex: invalid character"}
		}
		lo := hexNibble(s[i+1])
		if lo < 0 {
			return nil, &DecodeError{Pos: i + 1, Msg: "hex: invalid character"}
		}
		out[di] = byte(hi<<4 | lo)
		di++
	}
	return out, nil
}

// HexDecode decodes hexadecimal text (either case) into bytes. An odd length
// or a non-hex character yields a nil slice and a *DecodeError.
func HexDecode(s string) ([]byte, error) {
	return AppendHexDecode(nil, s)
}
