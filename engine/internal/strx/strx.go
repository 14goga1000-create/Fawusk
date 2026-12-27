package strx

import "engine/v2/internal/unicodepoint"

func foldByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func ToLower(s string) string {
	hasUpper := false
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			hasUpper = true
			break
		}
	}
	if !hasUpper {
		return s
	}
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		b[i] = foldByte(s[i])
	}
	return string(b)
}

func ToUpper(s string) string {
	hasLower := false
	for i := 0; i < len(s); i++ {
		if s[i] >= 'a' && s[i] <= 'z' {
			hasLower = true
			break
		}
	}
	if !hasLower {
		return s
	}
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		b[i] = c
	}
	return string(b)
}

func Contains(s, sub string) bool { return Index(s, sub) >= 0 }

func Index(s, sub string) int {
	if len(sub) == 0 {
		return 0
	}
	if len(sub) > len(s) {
		return -1
	}
	if len(sub) == 1 {
		return IndexByte(s, sub[0])
	}
	first := sub[0]
	limit := len(s) - len(sub)
	for i := 0; i <= limit; i++ {
		if s[i] != first {
			continue
		}
		j := 1
		for j < len(sub) && s[i+j] == sub[j] {
			j++
		}
		if j == len(sub) {
			return i
		}
	}
	return -1
}

func IndexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func HasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}

func HasSuffix(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func EqualFold(s, t string) bool {
	if len(s) != len(t) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if foldByte(s[i]) != foldByte(t[i]) {
			return false
		}
	}
	return true
}

func Join(elems []string, sep string) string {
	n := len(sep) * (len(elems) - 1)
	for _, e := range elems {
		n += len(e)
	}
	if n <= 0 {
		if len(elems) == 0 {
			return ""
		}
		return elems[0]
	}
	b := make([]byte, 0, n)
	for i, e := range elems {
		if i > 0 {
			b = append(b, sep...)
		}
		b = append(b, e...)
	}
	return string(b)
}

func Repeat(s string, count int) string {
	if count < 0 {
		panic("strx: negative Repeat count")
	}
	if count == 0 || len(s) == 0 {
		return ""
	}
	if count == 1 {
		return s
	}
	maxInt := int(^uint(0) >> 1)
	if len(s) > maxInt/count {
		panic("strx: Repeat output length overflow")
	}
	b := make([]byte, 0, len(s)*count)
	for i := 0; i < count; i++ {
		b = append(b, s...)
	}
	return string(b)
}

func Split(s, sep string) []string {
	if sep == "" {
		if len(s) == 0 {
			return []string{}
		}
		out := make([]string, 0, 8)
		for len(s) > 0 {
			if s[0] < 0x80 {
				out = append(out, s[:1])
				s = s[1:]
				continue
			}
			_, n := unicodepoint.DecodeRune([]byte(s))
			out = append(out, s[:n])
			s = s[n:]
		}
		return out
	}
	if !Contains(s, sep) {
		return []string{s}
	}
	out := make([]string, 0, 4)
	for {
		i := Index(s, sep)
		if i < 0 {
			out = append(out, s)
			return out
		}
		out = append(out, s[:i])
		s = s[i+len(sep):]
	}
}

func TrimRight(s, cutset string) string {
	var set [256]bool
	for i := 0; i < len(cutset); i++ {
		set[cutset[i]] = true
	}
	i := len(s)
	for i > 0 && set[s[i-1]] {
		i--
	}
	return s[:i]
}

func TrimLeft(s, cutset string) string {
	var set [256]bool
	for i := 0; i < len(cutset); i++ {
		set[cutset[i]] = true
	}
	i := 0
	for i < len(s) && set[s[i]] {
		i++
	}
	return s[i:]
}

func isASCIISpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\v' || c == '\f' || c == '\r'
}

func TrimSpace(s string) string {
	i := 0
	for i < len(s) && isASCIISpace(s[i]) {
		i++
	}
	j := len(s)
	for j > i && isASCIISpace(s[j-1]) {
		j--
	}
	return s[i:j]
}

func Map(f func(rune) rune, s string) string {
	if s == "" {
		return ""
	}
	buf := make([]byte, 0, len(s))
	changed := false
	for i := 0; i < len(s); {
		var r rune
		var n int
		if s[i] < 0x80 {
			r = rune(s[i])
			n = 1
		} else {
			r, n = unicodepoint.DecodeRune([]byte(s[i:]))
		}
		orig := r
		r = f(r)
		if r < 0 {
			changed = true
			i += n
			continue
		}
		if r != orig {
			changed = true
		}
		buf = unicodepoint.AppendRune(buf, r)
		i += n
	}
	if !changed {
		return s
	}
	return string(buf)
}

type Builder struct {
	buf []byte
}

func (b *Builder) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	return len(p), nil
}

func (b *Builder) WriteByte(c byte) error {
	b.buf = append(b.buf, c)
	return nil
}

func (b *Builder) WriteString(s string) (int, error) {
	b.buf = append(b.buf, s...)
	return len(s), nil
}

func (b *Builder) String() string { return string(b.buf) }
func (b *Builder) Len() int       { return len(b.buf) }
func (b *Builder) Bytes() []byte  { return b.buf }
func (b *Builder) Reset()         { b.buf = b.buf[:0] }
func (b *Builder) Grow(n int) {
	if n <= 0 {
		return
	}
	nb := make([]byte, len(b.buf), len(b.buf)+n)
	copy(nb, b.buf)
	b.buf = nb
}
