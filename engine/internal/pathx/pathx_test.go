package pathx

import (
	"path/filepath"
	"testing"
)

func TestPathParity(t *testing.T) {
	if Separator != filepath.Separator {
		t.Fatalf("separator mismatch")
	}
	pairs := [][2]string{
		{"", ""},
		{".", "."},
		{"a/../b", "a/../b"},
		{"a/b/c", "x"},
		{"a/b", "a/b/c"},
		{"a", "b"},
		{"/a/b", "/a/c"},
		{"C:/A/B", "c:/a/b"},
	}
	for _, p := range pairs {
		b, tgt := filepath.FromSlash(p[0]), filepath.FromSlash(p[1])
		if Base(b) != filepath.Base(b) || Dir(b) != filepath.Dir(b) || Ext(b) != filepath.Ext(b) {
			t.Fatalf("base/dir/ext mismatch for %q", b)
		}
		if filepath.IsAbs(b) != IsAbs(b) {
			t.Fatalf("isabs mismatch for %q", b)
		}
		if filepath.Clean(b) != Clean(b) || filepath.Join(b, tgt) != Join(b, tgt) {
			t.Fatalf("clean/join mismatch for %q %q", b, tgt)
		}
		grel, gerr := Rel(b, tgt)
		wrel, werr := filepath.Rel(b, tgt)
		if grel != wrel || (gerr == nil) != (werr == nil) {
			t.Fatalf("rel mismatch for %q %q", b, tgt)
		}
		gabs, gae := Abs(b)
		wabs, wae := filepath.Abs(b)
		if gabs != wabs || (gae == nil) != (wae == nil) {
			t.Fatalf("abs mismatch for %q", b)
		}
	}
	if FromSlash("a/b") != filepath.FromSlash("a/b") {
		t.Fatalf("FromSlash mismatch")
	}
}
