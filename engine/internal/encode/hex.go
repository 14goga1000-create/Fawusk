package encode

const hexAlphabet = "0123456789abcdef"

var hexVal [256]int8
var hexPair [256]uint16

func init() {
	for i := range hexVal {
		hexVal[i] = -1
	}
	for c := byte('0'); c <= '9'; c++ {
		hexVal[c] = int8(c - '0')
	}
	for c := byte('a'); c <= 'f'; c++ {
		hexVal[c] = int8(c-'a') + 10
		hexVal[c-('a'-'A')] = int8(c-'a') + 10
	}
	for i := 0; i < 256; i++ {
		hexPair[i] = uint16(hexAlphabet[i>>4]) | uint16(hexAlphabet[i&0x0f])<<8
	}
}

// hexNibble returns the value of an ASCII hex digit. It accepts both lower
// and upper case letters and returns -1 for any other byte.
func hexNibble(c byte) int {
	return int(hexVal[c])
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
		p := hexPair[v]
		out[di] = byte(p)
		out[di+1] = byte(p >> 8)
		di += 2
	}
	return out
}

// HexEncode returns the lower-case hexadecimal encoding of src (two
// characters per byte).
func HexEncode(src []byte) string {
	out := make([]byte, 2*len(src))
	for i, v := range src {
		p := hexPair[v]
		out[2*i] = byte(p)
		out[2*i+1] = byte(p >> 8)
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
		hi := hexVal[s[i]]
		if hi < 0 {
			return nil, &DecodeError{Pos: i, Msg: "hex: invalid character"}
		}
		lo := hexVal[s[i+1]]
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
