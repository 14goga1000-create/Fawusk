package av

import "unicode/utf8"

const (
	v7MaxEvidence    = 8
	v7MaxEvidenceLen = 160
	v7MaxSnippetLen  = 140
)

func v7Sanitize(s string, max int) string {
	if len(s) == 0 {
		return ""
	}
	out := make([]byte, 0, len(s))
	space := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == 0x7f {
			if !space {
				out = append(out, ' ')
				space = true
			}
			continue
		}
		out = append(out, c)
		space = c == ' '
	}
	res := string(out)
	for len(res) > 0 && (res[0] == ' ' || res[0] == '\t') {
		res = res[1:]
	}
	for len(res) > 0 && res[len(res)-1] == ' ' {
		res = res[:len(res)-1]
	}
	if max > 0 && len(res) > max {
		res = res[:max]
		for len(res) > 0 && !utf8.ValidString(res) {
			res = res[:len(res)-1]
		}
	}
	return res
}

func v7Evidence(detail string, extra []string) []string {
	out := make([]string, 0, v7MaxEvidence)
	seen := make(map[string]bool, v7MaxEvidence+1)
	add := func(s string) {
		if len(out) >= v7MaxEvidence {
			return
		}
		s = v7Sanitize(s, v7MaxEvidenceLen)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, e := range extra {
		add(e)
	}
	if len(out) == 0 && detail != "" {
		add(detail)
	}
	return out
}

func v7Snippet(data []byte, hints []string) string {
	if len(data) == 0 {
		return ""
	}
	for _, h := range hints {
		needle := v7Sanitize(h, 96)
		if len(needle) < 3 {
			continue
		}
		idx := v7IndexFold(data, []byte(needle))
		if idx < 0 {
			continue
		}
		start := idx - 36
		if start < 0 {
			start = 0
		}
		end := idx + len(needle) + 72
		if end > len(data) {
			end = len(data)
		}
		prefix := ""
		suffix := ""
		if start > 0 {
			prefix = "..."
		}
		if end < len(data) {
			suffix = "..."
		}
		part := v7Sanitize(string(data[start:end]), v7MaxSnippetLen-len(prefix)-len(suffix))
		if part == "" {
			continue
		}
		return prefix + part + suffix
	}
	end := len(data)
	if end > v7MaxSnippetLen {
		end = v7MaxSnippetLen
	}
	s := v7Sanitize(string(data[:end]), v7MaxSnippetLen)
	if s == "" {
		return ""
	}
	if len(data) > end {
		if len(s)+3 <= v7MaxSnippetLen {
			s += "..."
		}
	}
	return s
}

func v7IndexFold(hay []byte, needle []byte) int {
	if len(needle) == 0 || len(needle) > len(hay) {
		return -1
	}
	first := needle[0]
	if first >= 'A' && first <= 'Z' {
		first += 'a' - 'A'
	}
	limit := len(hay) - len(needle)
	for i := 0; i <= limit; i++ {
		b := hay[i]
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		if b != first {
			continue
		}
		ok := true
		for j := 1; j < len(needle); j++ {
			c := hay[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			n := needle[j]
			if n >= 'A' && n <= 'Z' {
				n += 'a' - 'A'
			}
			if c != n {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

func (a *avRun) attachFindingEvidence(f *Finding, source []byte, meta avFindingMeta) {
	if f == nil {
		return
	}
	f.RuleID = f.Rule
	f.Evidence = v7Evidence(f.Detail, meta.Evidence)
	snip := v7Sanitize(meta.Snippet, v7MaxSnippetLen)
	if snip == "" && len(source) > 0 {
		hints := append([]string{}, f.Evidence...)
		hints = append(hints, f.Rule)
		snip = v7Snippet(source, hints)
	}
	f.Snippet = snip
}
