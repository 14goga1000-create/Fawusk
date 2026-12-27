package archive

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	faweng "engine/v2/internal/faweng"
)

func TestEmptyOnlyArchiveAndLimits(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "onlyempty")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	opts := Options{Engine: faweng.Options{BlockSize: 64 << 10, Workers: 1, Level: faweng.LevelFast}}
	data := packTestArchive(t, []string{root}, opts)
	a, err := OpenReaderAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	dst := filepath.Join(base, "out")
	if err := a.ExtractTo(dst, ExtractOptions{}); err != nil {
		t.Fatalf("ExtractTo: %v", err)
	}
	if fi, err := os.Stat(filepath.Join(dst, "onlyempty")); err != nil || !fi.IsDir() {
		t.Fatalf("empty dir not extracted: %v", err)
	}
	if err := a.WriteEntry(&bytes.Buffer{}, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing entry error = %v", err)
	}
}
