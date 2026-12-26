package json

const hexDigits = "0123456789abcdef"

// Encode encodes v as compact JSON and returns the bytes. It validates
// Numbers, checks the nesting depth and reports problems as *EncodeError.
//
// Non-ASCII text is emitted as raw UTF-8. Quote, backslash and control
// characters below 0x20 are escaped; '<', '>', '&' and U+2028/U+2029 are not
// escaped (unlike encoding/json.Marshal). Invalid UTF-8 bytes in strings are
// replaced by raw UTF-8 U+FFFD, one per invalid byte.
func Encode(v Value) ([]byte, error) {
	return appendValue(make([]byte, 0, 64), v, 0)
}

// AppendEncode appends the compact JSON encoding of v to dst and returns the
// extended slice. On error it returns nil and an *EncodeError.
func AppendEncode(dst []byte, v Value) ([]byte, error) {
	return appendValue(dst, v, 0)
}

func appendValue(dst []byte, v Value, depth int) ([]byte, error) {
	switch v.Kind {
	case Null:
		return append(dst, "null"...), nil
	case Bool:
		if v.Bool {
			return append(dst, "true"...), nil
		}
		return append(dst, "false"...), nil
	case Number:
		if !validNumberLiteral(v.Num) {
			return nil, &EncodeError{Msg: "json: invalid number literal"}
		}
		return append(dst, v.Num...), nil
	case String:
		return AppendQuotedString(dst, v.Str), nil
	case Array:
		if depth >= MaxDepth {
			return nil, &EncodeError{Msg: "json: maximum nesting depth exceeded"}
		}
		dst = append(dst, '[')
		for i := range v.Arr {
			if i > 0 {
				dst = append(dst, ',')
			}
			var err error
			dst, err = appendValue(dst, v.Arr[i], depth+1)
			if err != nil {
				return nil, err
			}
		}
		return append(dst, ']'), nil
	case Object:
		if depth >= MaxDepth {
			return nil, &EncodeError{Msg: "json: maximum nesting depth exceeded"}
		}
		dst = append(dst, '{')
		for i := range v.Obj {
			if i > 0 {
				dst = append(dst, ',')
			}
			dst = AppendQuotedString(dst, v.Obj[i].Key)
			dst = append(dst, ':')
			var err error
			dst, err = appendValue(dst, v.Obj[i].Val, depth+1)
			if err != nil {
				return nil, err
			}
		}
		return append(dst, '}'), nil
	default:
		return nil, &EncodeError{Msg: "json: unknown value kind"}
	}
}

// AppendQuotedString appends s to dst as a JSON string literal, including the
// surrounding double quotes. Quote, backslash and control characters below
// 0x20 are escaped; non-ASCII text stays as raw UTF-8; each invalid UTF-8 byte
// is replaced with raw UTF-8 U+FFFD.
func AppendQuotedString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < 0x80 {
			switch c {
			case '"':
				dst = append(dst, '\\', '"')
			case '\\':
				dst = append(dst, '\\', '\\')
			case '\b':
				dst = append(dst, '\\', 'b')
			case '\f':
				dst = append(dst, '\\', 'f')
			case '\n':
				dst = append(dst, '\\', 'n')
			case '\r':
				dst = append(dst, '\\', 'r')
			case '\t':
				dst = append(dst, '\\', 't')
			default:
				if c < 0x20 {
					dst = append(dst, '\\', 'u', '0', '0', hexDigits[c>>4], hexDigits[c&0x0F])
				} else {
					dst = append(dst, c)
				}
			}
			i++
			continue
		}
		_, size, ok := decodeUTF8StringAt(s, i)
		if !ok {
			// Replace each invalid byte with U+FFFD (raw valid UTF-8), like encoding/json.
			dst = append(dst, 0xEF, 0xBF, 0xBD)
			i++
			continue
		}
		dst = append(dst, s[i:i+size]...)
		i += size
	}
	return append(dst, '"')
}

// QuoteString returns s as a JSON string literal, including the surrounding
// double quotes; see AppendQuotedString for the escaping rules.
func QuoteString(s string) string {
	buf := make([]byte, 0, len(s)+2)
	buf = AppendQuotedString(buf, s)
	return string(buf)
}
