package av

import (
	"context"
	"strings"
	"testing"
)

func avScanBytes(t *testing.T, name string, b, db []byte) Report {
	t.Helper()
	opts := Options{}
	if len(db) > 0 {
		parsed, err := ParseSignatureDB(db)
		if err != nil {
			t.Fatal(err)
		}
		opts.Signatures = parsed
	}
	r, err := Scan(context.Background(), Input{Name: name, Data: b}, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func hasFinding(r Report, rule, path, detail string) bool {
	for _, f := range r.Findings {
		if f.Rule == rule && f.Path == path && strings.Contains(f.Detail, detail) {
			return true
		}
	}
	return false
}
