package pathx

import (
	"path/filepath"
	"testing"
)

func TestPathEdgeParity(t *testing.T) {
	paths := []string{
		"", ".", "..", "a", "a/./b", "a/../..", "a/b/../../c", "/", "/a", "/a/", "/a/..",
		"C:", "C:/", "C:/a", "C:/a/", "C:/a/..", "C:a", "C:a/..", "C:a/../b", "C:/A/B", "c:/a/b",
		"//host/share", "//host/share/", "//host/share/..", "//host/share/a/..", "/..", "C:/..",
	}
	for _, p := range paths {
		b := filepath.FromSlash(p)
		if got, want := Clean(b), filepath.Clean(b); got != want {
			t.Fatalf("Clean(%q)=%q want %q", b, got, want)
		}
		if got, want := Base(b), filepath.Base(b); got != want {
			t.Fatalf("Base(%q)=%q want %q", b, got, want)
		}
		if got, want := Dir(b), filepath.Dir(b); got != want {
			t.Fatalf("Dir(%q)=%q want %q", b, got, want)
		}
		if got, want := Ext(b), filepath.Ext(b); got != want {
			t.Fatalf("Ext(%q)=%q want %q", b, got, want)
		}
		if got, want := IsAbs(b), filepath.IsAbs(b); got != want {
			t.Fatalf("IsAbs(%q)=%v want %v", b, got, want)
		}
	}
}
