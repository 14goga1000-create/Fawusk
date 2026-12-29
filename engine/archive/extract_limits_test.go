package archive

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestExtractLimitsBudget(t *testing.T) {
	root := testTree(t)
	a := openTestArchive(t, []string{root})
	cases := []struct {
		name string
		lim  ExtractLimits
	}{
		{"files", ExtractLimits{MaxFiles: 1}},
		{"total", ExtractLimits{MaxTotalBytes: 100}},
		{"entry", ExtractLimits{MaxEntryBytes: 100}},
		{"depth", ExtractLimits{MaxDepth: 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dst := filepath.Join(t.TempDir(), "out")
			err := a.ExtractTo(dst, ExtractOptions{Limits: tc.lim})
			if !errors.Is(err, ErrLimit) {
				t.Fatalf("ExtractTo error = %v, want ErrLimit", err)
			}
		})
	}
	dst := filepath.Join(t.TempDir(), "ok")
	if err := a.ExtractTo(dst, ExtractOptions{Limits: ExtractLimits{MaxFiles: 100, MaxTotalBytes: 1 << 30, MaxEntryBytes: 1 << 20, MaxDepth: 10}}); err != nil {
		t.Fatalf("ExtractTo under limits: %v", err)
	}
}
