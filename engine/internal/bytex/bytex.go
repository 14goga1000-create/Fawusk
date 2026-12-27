package bytex

import "engine/v2/internal/unicodepoint"

func foldByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func Contains(b, sub []byte) bool { return Index(b, sub) >= 0 }

func ContainsAny(b []byte, chars string) bool {
	for i := 0; i < len(b); i++ {
		for j := 0; j < len(chars); j++ {
			if b[i] == chars[j] {
				return true
			}
		}
	}
	return false
}

func Equal(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func HasPrefix(b, prefix []byte) bool {
	return len(b) >= len(prefix) && Equal(b[:len(prefix)], prefix)
}

func Index(b, sub []byte) int {
	if len(sub) == 0 {
		return 0
	}
	if len(sub) > len(b) {
		return -1
	}
	if len(sub) == 1 {
		return IndexByte(b, sub[0])
	}
	first := sub[0]
	limit := len(b) - len(sub)
	for i := 0; i <= limit; i++ {
		if b[i] != first {
			continue
		}
		j := 1
		for j < len(sub) && b[i+j] == sub[j] {
			j++
		}
		if j == len(sub) {
			return i
		}
	}
	return -1
}

func IndexByte(b []byte, c byte) int {
	for i := 0; i < len(b); i++ {
		if b[i] == c {
			return i
		}
	}
	return -1
}

func Count(b, sep []byte) int {
	if len(sep) == 0 {
		return unicodepoint.RuneCount(b) + 1
	}
	if len(b) == 0 {
		return 0
	}
	if len(sep) == 1 {
		c := sep[0]
		n := 0
		for i := 0; i < len(b); i++ {
			if b[i] == c {
				n++
			}
		}
		return n
	}
	n := 0
	for i := 0; i+len(sep) <= len(b); {
		if b[i] == sep[0] {
			j := 1
			for j < len(sep) && b[i+j] == sep[j] {
				j++
			}
			if j == len(sep) {
				n++
				i += len(sep)
				continue
			}
		}
		i++
	}
	return n
}

func ReplaceAll(b, old, new []byte) []byte {
	if len(old) == 0 {
		if len(b) == 0 {
			return append([]byte(nil), new...)
		}
		out := make([]byte, 0, len(b)+len(new)*(unicodepoint.RuneCount(b)+1))
		for i := 0; i < len(b); {
			out = append(out, new...)
			var n int
			if b[i] < 0x80 {
				out = append(out, b[i])
				i++
				continue
			}
			_, n = unicodepoint.DecodeRune(b[i:])
			out = append(out, b[i:i+n]...)
			i += n
		}
		out = append(out, new...)
		return out
	}
	if !Contains(b, old) {
		return append([]byte(nil), b...)
	}
	count := Count(b, old)
	out := make([]byte, 0, len(b)+count*(len(new)-len(old)))
	for {
		i := Index(b, old)
		if i < 0 {
			out = append(out, b...)
			return out
		}
		out = append(out, b[:i]...)
		out = append(out, new...)
		b = b[i+len(old):]
	}
}

func ToLower(b []byte) []byte {
	out := make([]byte, len(b))
	for i := 0; i < len(b); i++ {
		out[i] = foldByte(b[i])
	}
	return out
}

func ToUpper(b []byte) []byte {
	out := make([]byte, len(b))
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		out[i] = c
	}
	return out
}

func isASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

func TrimLeft(b []byte, cutset string) []byte {
	var set [256]bool
	for i := 0; i < len(cutset); i++ {
		set[cutset[i]] = true
	}
	i := 0
	for i < len(b) && set[b[i]] {
		i++
	}
	return b[i:]
}

func TrimRight(b []byte, cutset string) []byte {
	var set [256]bool
	for i := 0; i < len(cutset); i++ {
		set[cutset[i]] = true
	}
	j := len(b)
	for j > 0 && set[b[j-1]] {
		j--
	}
	return b[:j]
}

func TrimSpace(b []byte) []byte {
	i := 0
	for i < len(b) && isASCIISpace(b[i]) {
		i++
	}
	j := len(b)
	for j > i && isASCIISpace(b[j-1]) {
		j--
	}
	return b[i:j]
}

type Buffer struct {
	buf []byte
}

func (b *Buffer) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	return len(p), nil
}

func (b *Buffer) WriteByte(c byte) error {
	b.buf = append(b.buf, c)
	return nil
}

func (b *Buffer) WriteString(s string) (int, error) {
	b.buf = append(b.buf, s...)
	return len(s), nil
}

func (b *Buffer) Bytes() []byte  { return b.buf }
func (b *Buffer) String() string { return string(b.buf) }
func (b *Buffer) Len() int       { return len(b.buf) }
func (b *Buffer) Reset()         { b.buf = b.buf[:0] }
func (b *Buffer) Grow(n int) {
	if n <= 0 {
		return
	}
	nb := make([]byte, len(b.buf), len(b.buf)+n)
	copy(nb, b.buf)
	b.buf = nb
}
