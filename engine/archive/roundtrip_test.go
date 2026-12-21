package archive

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testTree(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "tree")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 200000)
	for i := range big {
		big[i] = byte((i*37 + i/7) % 251)
	}
	files := map[string][]byte{
		"a.txt":     []byte("hello fawarc\n"),
		"zero.txt":  {},
		"sub/b.bin": big,
	}
	mt := time.Date(2026, 12, 19, 12, 34, 56, 0, time.UTC)
	for name, data := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"empty", "sub", ""} {
		if err := os.Chtimes(filepath.Join(root, d), mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func packTestArchive(t *testing.T, roots []string, opts Options) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Pack(&buf, roots, opts); err != nil {
		t.Fatalf("Pack: %v", err)
	}
	return buf.Bytes()
}
