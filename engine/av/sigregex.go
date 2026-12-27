package av

import "engine/v2/internal/pattern"

// Single seam for custom SignatureDB regex signatures. Backed by the
// engine/internal/pattern bounded linear-time matcher (zero-import); the
// implicit (?is) prefix matches the previous regexp-based behavior.
type avSigRegexp struct {
	re *pattern.Regexp
}

func avCompileSigRegexp(expr string) (*avSigRegexp, error) {
	re, err := pattern.Compile("(?is)" + expr)
	if err != nil {
		return nil, err
	}
	return &avSigRegexp{re: re}, nil
}

func (r *avSigRegexp) match(data []byte) bool {
	return r != nil && r.re != nil && r.re.Match(data)
}
