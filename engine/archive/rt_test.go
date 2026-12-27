package archive

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	faweng "engine/v2/internal/faweng"
)

func TestRoundTripDeterminism(t *testing.T) {
	root := testTree(t)
	opts := Options{Engine: faweng.Options{BlockSize: 64 << 10, Workers: 2, Level: faweng.LevelFast}}
	b1 := packTestArchive(t, []string{root}, opts)
	b2 := packTestArchive(t, []string{root}, opts)
	if !bytes.Equal(b1, b2) {
		t.Fatalf("pack is not deterministic: %d vs %d bytes", len(b1), len(b2))
	}
	ap := filepath.Join(t.TempDir(), "a.faw")
	if err := os.WriteFile(ap, b1, 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := Open(ap)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ents := a.Entries()
	want := []string{"tree", "tree/a.txt", "tree/empty", "tree/sub", "tree/sub/b.bin", "tree/zero.txt"}
	if len(ents) != len(want) {
		t.Fatalf("entries=%d want %d", len(ents), len(want))
	}
	for i, e := range ents {
		if e.Path != want[i] {
			t.Fatalf("order[%d]=%q want %q", i, e.Path, want[i])
		}
		if e.IsDir != (e.Path == "tree" || e.Path == "tree/empty" || e.Path == "tree/sub") {
			t.Fatalf("dir flag wrong for %+v", e)
		}
		if !e.ModTime.Equal(time.Date(2026, 12, 19, 12, 34, 56, 0, time.UTC)) {
			t.Fatalf("mtime not preserved for %s: %v", e.Path, e.ModTime)
		}
		if !e.IsDir {
			data, err := os.ReadFile(filepath.Join(filepath.Dir(root), filepath.FromSlash(e.Path)))
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(data)
			if e.SHA256 != sum || e.Size != uint64(len(data)) {
				t.Fatalf("metadata mismatch for %s", e.Path)
			}
		}
	}
	if err := a.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	var fb bytes.Buffer
	if err := a.WriteEntry(&fb, "tree/a.txt"); err != nil || fb.String() != "hello fawarc\n" {
		t.Fatalf("WriteEntry: %q err=%v", fb.String(), err)
	}
	if err := a.WriteEntry(io.Discard, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing entry err=%v", err)
	}
}
