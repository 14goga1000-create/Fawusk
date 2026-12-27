package av

import "engine/v2/internal/bytex"

func avV2LocalLower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		c += 'a' - 'A'
	}
	return c
}

func avV2ContainsFold(b []byte, word string) bool {
	n := len(word)
	if n == 0 {
		return true
	}
	if n > len(b) {
		return false
	}
	for i := 0; i+n <= len(b); i++ {
		j := 0
		for j < n && avV2LocalLower(b[i+j]) == word[j] {
			j++
		}
		if j == n {
			return true
		}
	}
	return false
}

// avV2PDFMarkNames scans PDF name tokens in one pass without allocating a
// lowercased copy of the whole buffer. It returns true if an object-stream
// name (/ObjStm) was seen.
func avV2PDFMarkNames(b []byte, p *avPDFAnalysis) bool {
	objstm := false
	for i := 0; i < len(b); {
		rel := bytex.IndexByte(b[i:], '/')
		if rel < 0 {
			break
		}
		j := i + rel + 1
		k := j
		for k < len(b) && k-j < 24 {
			c := avV2LocalLower(b[k])
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')) {
				break
			}
			k++
		}
		if k == j {
			i = j
			continue
		}
		eq := func(word string) bool {
			if k-j != len(word) {
				return false
			}
			for x := j; x < k; x++ {
				if avV2LocalLower(b[x]) != word[x-j] {
					return false
				}
			}
			return true
		}
		switch {
		case eq("javascript"), eq("js"):
			p.JavaScript = true
		case eq("openaction"), eq("aa"):
			p.OpenAction = true
		case eq("launch"):
			p.Launch = true
		case eq("xfa"):
			p.XFA = true
		case eq("embeddedfile"):
			p.EmbeddedFiles++
		case eq("objstm"):
			objstm = true
		}
		i = k
	}
	return objstm
}
