package archive

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractRejectsSymlinkDestination050(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "tree")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Pack(&buf, []string{root}, Options{}); err != nil {
		t.Fatal(err)
	}
	a, err := OpenReaderAt(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(base, "out")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(dst, "tree")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := a.ExtractTo(dst, ExtractOptions{}); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("ExtractTo symlink destination error = %v, want ErrUnsafePath", err)
	}
}
