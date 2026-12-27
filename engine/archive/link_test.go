package archive

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	faweng "engine/v2/internal/faweng"
)

func TestSymlinkOptions(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "tree")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink("a.txt", link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	opts := Options{Engine: faweng.Options{BlockSize: 64 << 10, Workers: 1, Level: faweng.LevelFast}}
	var buf = new(bytes.Buffer)
	if err := Pack(buf, []string{root}, opts); !errors.Is(err, ErrUnsafePath) && !errors.Is(err, ErrUnsupported) {
		t.Fatalf("Pack with symlink error = %v", err)
	}
}
