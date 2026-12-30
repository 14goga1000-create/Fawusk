package facade

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"engine/v2/faw5"
)

func TestConvertKeepsNestedDirsZeroSize(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(filepath.Join(src, "nested", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(tmp, "in.faw5")
	f, err := os.Create(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := faw5.Pack(f, []string{src}, faw5.DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(tmp, "out.faw5")
	st, err := Convert(context.Background(), in, out, ConvertOptions{Overwrite: true})
	if err != nil {
		t.Fatal(err)
	}
	if st.Dirs == 0 || st.Files != 1 {
		t.Fatalf("unexpected stats: %+v", st)
	}
	a, err := faw5.Open(out, faw5.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
	dirs := 0
	for _, e := range a.Entries() {
		if e.IsDir {
			dirs++
			if e.Size != 0 {
				t.Fatalf("dir %q size = %d, want 0", e.Name, e.Size)
			}
		}
	}
	if dirs < 3 {
		t.Fatalf("dirs = %d, want >= 3", dirs)
	}
}
