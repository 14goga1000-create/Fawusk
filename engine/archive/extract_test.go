package archive

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	faweng "engine/v2/internal/faweng"
)

func openTestArchive(t *testing.T, roots []string) *Archive {
	t.Helper()
	opts := Options{Engine: faweng.Options{BlockSize: 64 << 10, Workers: 2, Level: faweng.LevelFast}}
	data := packTestArchive(t, roots, opts)
	p := filepath.Join(t.TempDir(), "a.faw")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	a, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func TestExtractAllAndSelective(t *testing.T) {
	root := testTree(t)
	a := openTestArchive(t, []string{root})
	dst := filepath.Join(t.TempDir(), "all")
	if err := a.ExtractTo(dst, ExtractOptions{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "tree", "a.txt"))
	if err != nil || string(got) != "hello fawarc\n" {
		t.Fatalf("a.txt: %q %v", got, err)
	}
	if st, err := os.Stat(filepath.Join(dst, "tree", "zero.txt")); err != nil || st.Size() != 0 {
		t.Fatalf("zero.txt: %v %v", st, err)
	}
	if st, err := os.Stat(filepath.Join(dst, "tree", "empty")); err != nil || !st.IsDir() {
		t.Fatalf("empty dir: %v %v", st, err)
	}
	if st, err := os.Stat(filepath.Join(dst, "tree", "sub", "b.bin")); err != nil || st.Size() != 200000 {
		t.Fatalf("b.bin: %v %v", st, err)
	}
	if st, _ := os.Stat(filepath.Join(dst, "tree", "a.txt")); !st.ModTime().Equal(time.Date(2026, 12, 19, 12, 34, 56, 0, time.UTC)) {
		t.Fatalf("mtime not preserved: %v", st.ModTime())
	}
	only := filepath.Join(t.TempDir(), "only")
	if err := a.ExtractTo(only, ExtractOptions{Selector: Selector{Names: []string{"tree/a.txt"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(only, "tree", "sub", "b.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected b.bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(only, "tree", "a.txt"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := a.ExtractTo(only, ExtractOptions{Selector: Selector{Names: []string{"tree/a.txt"}}}); !errors.Is(err, ErrExists) {
		t.Fatalf("expected ErrExists, got %v", err)
	}
	if err := a.ExtractTo(only, ExtractOptions{Overwrite: true, Selector: Selector{Names: []string{"tree/a.txt"}}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(only, "tree", "a.txt")); string(got) != "hello fawarc\n" {
		t.Fatalf("overwrite failed: %q", got)
	}
	selDir := filepath.Join(t.TempDir(), "dir")
	if err := a.ExtractTo(selDir, ExtractOptions{Selector: Selector{Dirs: []string{"tree/sub"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(selDir, "tree", "sub", "b.bin")); err != nil {
		t.Fatal(err)
	}
	if err := a.ExtractTo(filepath.Join(t.TempDir(), "none"), ExtractOptions{Selector: Selector{Names: []string{"nope"}}}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
