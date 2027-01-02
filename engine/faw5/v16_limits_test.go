package faw5

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestV16MaxEntriesLimit(t *testing.T) {
	src := t.TempDir()
	root := filepath.Join(src, "data")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	opts := DefaultOptions()
	opts.MaxEntries = 3
	var buf bytes.Buffer
	if _, err := Pack(&buf, []string{root}, opts); err != nil {
		t.Fatalf("pack within limit: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "c.txt"), []byte("c"), 0o644); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	_, err := Pack(&buf, []string{root}, opts)
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("pack over limit err=%v want ErrLimit", err)
	}
	if opts.MaxEntries < 0 {
		t.Fatal("unreachable")
	}
	neg := DefaultOptions()
	neg.MaxEntries = -1
	if _, err := Pack(&buf, []string{root}, neg); err == nil {
		t.Fatal("negative MaxEntries must fail")
	}
}
