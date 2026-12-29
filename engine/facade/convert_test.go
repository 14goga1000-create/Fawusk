package facade

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"engine/v2/archive"
	"engine/v2/faw5"
	"engine/v2/internal/zip"
)

func convertTestZipFile(t *testing.T, path string) {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	mt := time.Unix(1700000000, 0).UTC()
	if err := zw.Add("top/hello.txt", []byte("hello faw5 beta4\n"), zip.Deflate, mt); err != nil {
		t.Fatal(err)
	}
	if err := zw.Add("top/sub/data.bin", bytes.Repeat([]byte("abc123"), 900), zip.Store, mt); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestConvertZipFaw5Zip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.zip")
	convertTestZipFile(t, src)
	f5 := filepath.Join(dir, "out.faw5")
	st, err := Convert(context.Background(), src, f5, ConvertOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if st.SourceFormat != "zip" || st.TargetFormat != "faw5" || st.Files != 2 || st.RawBytes == 0 {
		t.Fatalf("bad stats: %+v", st)
	}
	a, err := faw5.Open(f5, faw5.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Entry("top/hello.txt"); !ok {
		t.Fatal("missing top/hello.txt")
	}
	rc, err := a.Open("top/sub/data.bin")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || !bytes.Equal(got, bytes.Repeat([]byte("abc123"), 900)) {
		t.Fatalf("content mismatch: %v len=%d", err, len(got))
	}
	a.Close()
	z2 := filepath.Join(dir, "back.zip")
	if _, err := Convert(context.Background(), f5, z2, ConvertOptions{}); err != nil {
		t.Fatal(err)
	}
	fa, err := os.Open(z2)
	if err != nil {
		t.Fatal(err)
	}
	fi, _ := fa.Stat()
	zr, err := zip.NewReader(fa, fi.Size())
	fa.Close()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, f := range zr.Files {
		seen[f.Name] = true
	}
	if !seen["top/hello.txt"] || !seen["top/sub/data.bin"] {
		t.Fatalf("zip entries: %v", seen)
	}
}

func TestConvertLimitsAndOverwrite(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.zip")
	convertTestZipFile(t, src)
	dst := filepath.Join(dir, "out.fawarc")
	_, err := Convert(context.Background(), src, dst, ConvertOptions{Limits: archive.ExtractLimits{MaxFiles: 1}})
	if !errors.Is(err, archive.ErrLimit) {
		t.Fatalf("want ErrLimit, got %v", err)
	}
	if _, serr := os.Stat(dst); !errors.Is(serr, os.ErrNotExist) {
		t.Fatalf("destination written on failed convert: %v", serr)
	}
	st, err := Convert(context.Background(), src, dst, ConvertOptions{})
	if err != nil || st.TargetFormat != "fawarc" {
		t.Fatalf("fawarc convert: %+v %v", st, err)
	}
	if _, err := Convert(context.Background(), src, dst, ConvertOptions{}); !errors.Is(err, os.ErrExist) {
		t.Fatalf("want ErrExist without overwrite, got %v", err)
	}
	if _, err := Convert(context.Background(), src, dst, ConvertOptions{Overwrite: true}); err != nil {
		t.Fatalf("overwrite failed: %v", err)
	}
	a, err := archive.Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Entries()) == 0 {
		t.Fatal("empty fawarc")
	}
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
	a.Close()
}
