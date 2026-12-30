package zipfast

import (
	stdzip "archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStdlibInteropModesAndFast(t *testing.T) {
	path := filepath.Join(t.TempDir(), "interop.zip")
	w, err := CreateFast(path)
	if err != nil {
		t.Fatal(err)
	}
	mod := time.Unix(1700000000, 0).UTC()
	if err := w.AddMode("run.sh", []byte("echo hi"), MethodDeflate, mod, 0o100755); err != nil {
		t.Fatal(err)
	}
	if err := w.AddMode("link", []byte("run.sh"), MethodStore, mod, os.ModeSymlink|0o777); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("plain.txt", []byte("plain"), MethodStore, mod); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("dir/", nil, MethodStore, mod); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := stdzip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	modes := map[string]os.FileMode{}
	for _, f := range zr.File {
		modes[f.Name] = f.Mode()
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
	}
	if got := modes["run.sh"]; got.Perm() != 0o755 || got.IsDir() {
		t.Fatalf("run.sh mode = %v", got)
	}
	if got := modes["link"]; got&os.ModeSymlink == 0 || got.Perm() != 0o777 {
		t.Fatalf("link mode = %v", got)
	}
	if got := modes["plain.txt"]; got.Perm() != 0o666 {
		t.Fatalf("plain mode = %v", got)
	}
	if got := modes["dir/"]; !got.IsDir() || got.Perm() != 0o777 {
		t.Fatalf("dir mode = %v", got)
	}
	var buf bytes.Buffer
	for _, f := range zr.File {
		if f.Name == "run.sh" {
			rc, _ := f.Open()
			io.Copy(&buf, rc)
			rc.Close()
		}
	}
	if buf.String() != "echo hi" {
		t.Fatalf("run.sh data = %q", buf.String())
	}
}
