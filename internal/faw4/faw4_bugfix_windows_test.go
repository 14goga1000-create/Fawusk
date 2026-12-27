//go:build windows

package faw4

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"syscall"
)

func TestFAW4BugfixWindowsHiddenReadonlyAttributes(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if e := os.MkdirAll(src, 0700); e != nil {
		t.Fatal(e)
	}
	hidden := filepath.Join(src, "hidden-system.dat")
	if e := os.WriteFile(hidden, []byte("hidden-content"), 0600); e != nil {
		t.Fatal(e)
	}
	if p, e := syscall.UTF16PtrFromString(hidden); e == nil {
		if e := syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM); e != nil {
			t.Logf("cannot set hidden/system attributes: %v", e)
		}
	}
	ro := filepath.Join(src, "readonly.txt")
	if e := os.WriteFile(ro, []byte("readonly-content"), 0600); e != nil {
		t.Fatal(e)
	}
	os.Chmod(ro, 0444)
	out := filepath.Join(root, "attrs.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd"})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatalf("pack hidden/readonly: %v", e)
	}
	dest := filepath.Join(root, "dest")
	if e := unpack(ctx, out, dest, nil); e != nil {
		t.Fatal(e)
	}
	for name, want := range map[string]string{
		"hidden-system.dat": "hidden-content",
		"readonly.txt":      "readonly-content",
	} {
		got, e := os.ReadFile(filepath.Join(dest, "src", name))
		if e != nil || string(got) != want {
			t.Fatalf("%s: got %q err=%v", name, got, e)
		}
	}
	st, e := os.Stat(filepath.Join(dest, "src", "readonly.txt"))
	if e != nil {
		t.Fatal(e)
	}
	if st.Mode().Perm()&0200 != 0 {
		t.Fatalf("readonly mode not restored: %v", st.Mode().Perm())
	}
}
