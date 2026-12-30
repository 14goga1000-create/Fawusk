package encode

// base64AlphabetStandard is the RFC 4648 section 4 alphabet.
const base64AlphabetStandard = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// base64AlphabetURL is the RFC 4648 section 5 URL- and filename-safe alphabet.
const base64AlphabetURL = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

func makeBase64DecodeTable(alphabet string) *[256]int8 {
	t := new([256]int8)
	for i := range t {
		t[i] = -1
	}
	for i := 0; i < len(alphabet); i++ {
		t[alphabet[i]] = int8(i)
	}
	return t
}

var (
	base64StdDecodeTable = makeBase64DecodeTable(base64AlphabetStandard)
	base64URLDecodeTable = makeBase64DecodeTable(base64AlphabetURL)
)

// appendBase64Encode appends the base64 encoding of src to dst. When padded
// is false, trailing '=' characters are omitted.
func appendBase64Encode(dst, src []byte, alphabet string, padded bool) []byte {
	n := len(src)
	if n == 0 {
		return dst
	}
	full := n / 3
	rem := n % 3
	outLen := full * 4
	if rem != 0 {
		if padded {
			outLen += 4
		} else {
			outLen += rem + 1
		}
	}
	if cap(dst)-len(dst) < outLen {
		grown := make([]byte, len(dst), len(dst)+outLen)
		copy(grown, dst)
		dst = grown
	}
	out := dst[:len(dst)+outLen]
	di := len(dst)
	si := 0
	table := &base64StdPair
	if alphabet == base64AlphabetURL {
		table = &base64URLPair
	}
	for si+3 <= n {
		v := uint32(src[si])<<16 | uint32(src[si+1])<<8 | uint32(src[si+2])
		p := table[v>>12]
		q := table[v&0xfff]
		out[di] = byte(p >> 8)
		out[di+1] = byte(p)
		out[di+2] = byte(q >> 8)
		out[di+3] = byte(q)
		si += 3
		di += 4
	}
	switch rem {
	case 1:
		v := uint32(src[si]) << 16
		out[di] = alphabet[v>>18&0x3f]
		out[di+1] = alphabet[v>>12&0x3f]
		if padded {
			out[di+2] = '='
			out[di+3] = '='
		}
	case 2:
		v := uint32(src[si])<<16 | uint32(src[si+1])<<8
		out[di] = alphabet[v>>18&0x3f]
		out[di+1] = alphabet[v>>12&0x3f]
		out[di+2] = alphabet[v>>6&0x3f]
		if padded {
			out[di+3] = '='
		}
	}
	return out
}

func base64EncodeString(src []byte, alphabet string, padded bool) string {
	return string(appendBase64Encode(make([]byte, 0, (len(src)+2)/3*4), src, alphabet, padded))
}

// Base64Encode returns the standard padded base64 encoding of src (RFC 4648
// section 4, alphabet A-Z a-z 0-9 + / with '=' padding).
func Base64Encode(src []byte) string {
	return base64EncodeString(src, base64AlphabetStandard, true)
}

// Base64EncodeRaw returns the standard unpadded ("raw") base64 encoding of src.
func Base64EncodeRaw(src []byte) string {
	return base64EncodeString(src, base64AlphabetStandard, false)
}

// Base64URLEncode returns the URL- and filename-safe padded base64 encoding of
// src (RFC 4648 section 5, alphabet A-Z a-z 0-9 - _ with '=' padding).
func Base64URLEncode(src []byte) string {
	return base64EncodeString(src, base64AlphabetURL, true)
}

// Base64URLEncodeRaw returns the URL-safe unpadded ("raw") base64 encoding of
// src.
func Base64URLEncodeRaw(src []byte) string {
	return base64EncodeString(src, base64AlphabetURL, false)
}

// AppendBase64Encode appends the standard padded base64 encoding of src to dst.
func AppendBase64Encode(dst, src []byte) []byte {
	return appendBase64Encode(dst, src, base64AlphabetStandard, true)
}

// AppendBase64EncodeRaw appends the standard unpadded base64 encoding of src
// to dst.
func AppendBase64EncodeRaw(dst, src []byte) []byte {
	return appendBase64Encode(dst, src, base64AlphabetStandard, false)
}

// AppendBase64URLEncode appends the URL-safe padded base64 encoding of src to
// dst.
func AppendBase64URLEncode(dst, src []byte) []byte {
	return appendBase64Encode(dst, src, base64AlphabetURL, true)
}

// AppendBase64URLEncodeRaw appends the URL-safe unpadded base64 encoding of
// src to dst.
func AppendBase64URLEncodeRaw(dst, src []byte) []byte {
	return appendBase64Encode(dst, src, base64AlphabetURL, false)
}

func base64Error(pos int, msg string) error {
	return &DecodeError{Pos: pos, Msg: msg}
}

// appendBase64Decode decodes s and appends the result to dst. Decoding is
// strict:
//
//   - No whitespace or line breaks are skipped.
//   - Padded mode requires len(s) to be a multiple of 4 and '=' only as the
//     final one or two characters of the last quantum.
//   - Raw mode rejects '=' entirely and lengths congruent to 1 mod 4.
//   - Non-zero trailing bits in the final quantum are rejected so each input
//     has exactly one canonical encoding.
//
// The returned slice aliases dst on success and is nil on error. The amount of
// memory allocated is bounded by the decoded length.
func appendBase64Decode(dst []byte, s string, dec *[256]int8, padded bool) ([]byte, error) {
	n := len(s)
	if n == 0 {
		return dst, nil
	}
	if padded {
		if n%4 != 0 {
			return nil, base64Error(n-n%4, "base64: invalid input length")
		}
	} else if n%4 == 1 {
		return nil, base64Error(n-1, "base64: invalid input length")
	}

	groups := n / 4
	rem := n % 4
	outLen := groups * 3
	if !padded {
		if rem == 2 {
			outLen++
		} else if rem == 3 {
			outLen += 2
		}
	}
	if cap(dst)-len(dst) < outLen {
		grown := make([]byte, len(dst), len(dst)+outLen)
		copy(grown, dst)
		dst = grown
	}
	start := len(dst)
	out := dst[:start+outLen]
	di := start
	i := 0

	dt := base64StdDec4
	if dec == base64URLDecodeTable {
		dt = base64URLDec4
	}
	if padded {
		// All quanta except the last must be complete and unpadded.
		limit := n - 4
		for i+8 <= limit {
			v := dt[0][s[i]] | dt[1][s[i+1]] | dt[2][s[i+2]] | dt[3][s[i+3]]
			w := dt[0][s[i+4]] | dt[1][s[i+5]] | dt[2][s[i+6]] | dt[3][s[i+7]]
			if (v|w)&(1<<31) != 0 {
				for k := 0; k < 8; k++ {
					if dec[s[i+k]] < 0 {
						return nil, base64Error(i+k, "base64: invalid character")
					}
				}
			}
			out[di] = byte(v >> 16)
			out[di+1] = byte(v >> 8)
			out[di+2] = byte(v)
			out[di+3] = byte(w >> 16)
			out[di+4] = byte(w >> 8)
			out[di+5] = byte(w)
			di += 6
			i += 8
		}
		for i < limit {
			v := dt[0][s[i]] | dt[1][s[i+1]] | dt[2][s[i+2]] | dt[3][s[i+3]]
			if v&(1<<31) != 0 {
				for k := 0; k < 4; k++ {
					if dec[s[i+k]] < 0 {
						return nil, base64Error(i+k, "base64: invalid character")
					}
				}
			}
			out[di] = byte(v >> 16)
			out[di+1] = byte(v >> 8)
			out[di+2] = byte(v)
			di += 3
			i += 4
		}
		v0 := dec[s[i]]
		v1 := dec[s[i+1]]
		if v0 < 0 {
			return nil, base64Error(i, "base64: invalid character")
		}
		if v1 < 0 {
			return nil, base64Error(i+1, "base64: invalid character")
		}
		switch {
		case s[i+2] == '=':
			if s[i+3] != '=' {
				return nil, base64Error(i+3, "base64: malformed padding")
			}
			if v1&0x0f != 0 {
				return nil, base64Error(i+1, "base64: non-zero trailing bits")
			}
			out[di] = byte(v0<<2 | v1>>4)
			di++
			out = out[:di]
		case s[i+3] == '=':
			v2 := dec[s[i+2]]
			if v2 < 0 {
				return nil, base64Error(i+2, "base64: invalid character")
			}
			if v2&0x03 != 0 {
				return nil, base64Error(i+2, "base64: non-zero trailing bits")
			}
			out[di] = byte(v0<<2 | v1>>4)
			out[di+1] = byte(v1<<4 | v2>>2)
			di += 2
			out = out[:di]
		default:
			v2 := dec[s[i+2]]
			v3 := dec[s[i+3]]
			if v2 < 0 {
				return nil, base64Error(i+2, "base64: invalid character")
			}
			if v3 < 0 {
				return nil, base64Error(i+3, "base64: invalid character")
			}
			out[di] = byte(v0<<2 | v1>>4)
			out[di+1] = byte(v1<<4 | v2>>2)
			out[di+2] = byte(v2<<6 | v3)
			di += 3
			out = out[:di]
		}
		return out, nil
	}

	// Raw (unpadded) mode: decode complete groups, then a 2- or 3-char tail.
	full := groups * 4
	for i+8 <= full {
		v := dt[0][s[i]] | dt[1][s[i+1]] | dt[2][s[i+2]] | dt[3][s[i+3]]
		w := dt[0][s[i+4]] | dt[1][s[i+5]] | dt[2][s[i+6]] | dt[3][s[i+7]]
		if (v|w)&(1<<31) != 0 {
			for k := 0; k < 8; k++ {
				if dec[s[i+k]] < 0 {
					return nil, base64Error(i+k, "base64: invalid character")
				}
			}
		}
		out[di] = byte(v >> 16)
		out[di+1] = byte(v >> 8)
		out[di+2] = byte(v)
		out[di+3] = byte(w >> 16)
		out[di+4] = byte(w >> 8)
		out[di+5] = byte(w)
		di += 6
		i += 8
	}
	for i < full {
		v := dt[0][s[i]] | dt[1][s[i+1]] | dt[2][s[i+2]] | dt[3][s[i+3]]
		if v&(1<<31) != 0 {
			for k := 0; k < 4; k++ {
				if dec[s[i+k]] < 0 {
					return nil, base64Error(i+k, "base64: invalid character")
				}
			}
		}
		out[di] = byte(v >> 16)
		out[di+1] = byte(v >> 8)
		out[di+2] = byte(v)
		di += 3
		i += 4
	}
	switch rem {
	case 2:
		v0 := dec[s[i]]
		v1 := dec[s[i+1]]
		if v0 < 0 {
			return nil, base64Error(i, "base64: invalid character")
		}
		if v1 < 0 {
			return nil, base64Error(i+1, "base64: invalid character")
		}
		if v1&0x0f != 0 {
			return nil, base64Error(i+1, "base64: non-zero trailing bits")
		}
		out[di] = byte(v0<<2 | v1>>4)
		di++
	case 3:
		v0 := dec[s[i]]
		v1 := dec[s[i+1]]
		v2 := dec[s[i+2]]
		if v0 < 0 {
			return nil, base64Error(i, "base64: invalid character")
		}
		if v1 < 0 {
			return nil, base64Error(i+1, "base64: invalid character")
		}
		if v2 < 0 {
			return nil, base64Error(i+2, "base64: invalid character")
		}
		if v2&0x03 != 0 {
			return nil, base64Error(i+2, "base64: non-zero trailing bits")
		}
		out[di] = byte(v0<<2 | v1>>4)
		out[di+1] = byte(v1<<4 | v2>>2)
		di += 2
	}
	return out[:di], nil
}

// Base64Decode decodes standard padded base64 text. See appendBase64Decode
// for the strictness rules. On error it returns nil and a *DecodeError.
func Base64Decode(s string) ([]byte, error) {
	return appendBase64Decode(nil, s, base64StdDecodeTable, true)
}

// Base64DecodeRaw decodes standard unpadded base64 text.
func Base64DecodeRaw(s string) ([]byte, error) {
	return appendBase64Decode(nil, s, base64StdDecodeTable, false)
}

// Base64URLDecode decodes URL-safe padded base64 text.
func Base64URLDecode(s string) ([]byte, error) {
	return appendBase64Decode(nil, s, base64URLDecodeTable, true)
}

// Base64URLDecodeRaw decodes URL-safe unpadded base64 text.
func Base64URLDecodeRaw(s string) ([]byte, error) {
	return appendBase64Decode(nil, s, base64URLDecodeTable, false)
}

// AppendBase64Decode appends the decoding of standard padded base64 text to
// dst. On error it returns nil and a *DecodeError.
func AppendBase64Decode(dst []byte, s string) ([]byte, error) {
	return appendBase64Decode(dst, s, base64StdDecodeTable, true)
}

// AppendBase64DecodeRaw appends the decoding of standard unpadded base64 text
// to dst.
func AppendBase64DecodeRaw(dst []byte, s string) ([]byte, error) {
	return appendBase64Decode(dst, s, base64StdDecodeTable, false)
}

// AppendBase64URLDecode appends the decoding of URL-safe padded base64 text to
// dst.
func AppendBase64URLDecode(dst []byte, s string) ([]byte, error) {
	return appendBase64Decode(dst, s, base64URLDecodeTable, true)
}

// AppendBase64URLDecodeRaw appends the decoding of URL-safe unpadded base64
// text to dst.
func AppendBase64URLDecodeRaw(dst []byte, s string) ([]byte, error) {
	return appendBase64Decode(dst, s, base64URLDecodeTable, false)
}
