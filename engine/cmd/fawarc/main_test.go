package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLICommands(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "src")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "b.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	arc := filepath.Join(base, "a.faw")
	calls := []struct {
		args []string
		code int
		sub  string
	}{
		{[]string{"version"}, 0, "fawarc 0.2.0 (FAWARC01 v1)"},
		{[]string{"pack", "-level", "fast", arc, root}, 0, "packed "},
		{[]string{"list", arc}, 0, "src/sub/b.txt"},
		{[]string{"verify", arc}, 0, "OK entries=4 total_data=11"},
		{[]string{"extract", "-name", "src/a.txt", arc, filepath.Join(base, "o1")}, 0, "extracted 1 entries"},
		{[]string{"unpack", arc, filepath.Join(base, "o2")}, 0, "extracted 4 entries"},
		{[]string{"bogus"}, 2, "unknown command"},
		{[]string{"verify", filepath.Join(base, "missing")}, 1, "fawarc:"},
	}
	for _, tc := range calls {
		var out, errb bytes.Buffer
		if code := run(tc.args, &out, &errb); code != tc.code {
			t.Fatalf("run(%v) code=%d want %d out=%q err=%q", tc.args, code, tc.code, out.String(), errb.String())
		}
		if !strings.Contains(out.String()+errb.String(), tc.sub) {
			t.Fatalf("run(%v) output %q missing %q", tc.args, out.String()+errb.String(), tc.sub)
		}
	}
	if b, err := os.ReadFile(filepath.Join(base, "o1", "src", "a.txt")); err != nil || string(b) != "hello" {
		t.Fatalf("extracted file bad: %q %v", b, err)
	}
}
