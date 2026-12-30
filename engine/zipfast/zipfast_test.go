package zipfast

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestZipfastRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.zip")
	w, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	mod := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	data := bytes.Repeat([]byte("zipfast payload "), 500)
	if err := w.Add("a.txt", []byte("hello"), MethodStore, mod); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("b.bin", data, MethodDeflate, mod); err != nil {
		t.Fatal(err)
	}
	rc, err := w.Create("dir/c.txt", MethodDeflate, mod)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rc.Write(data[:1000]); err != nil {
		t.Fatal(err)
	}
	if err := rc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("dir/", nil, MethodStore, mod); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ents := r.Entries()
	if len(ents) != 4 {
		t.Fatalf("entries = %d", len(ents))
	}
	var dirSeen bool
	for _, e := range ents {
		if e.Name == "dir/" {
			dirSeen = e.IsDir
		}
	}
	if !dirSeen {
		t.Fatalf("dir entry missing")
	}
	read := func(name string) []byte {
		rc, err := r.Open(name)
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		defer rc.Close()
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return b
	}
	if got := string(read("a.txt")); got != "hello" {
		t.Fatalf("a.txt = %q", got)
	}
	if !bytes.Equal(read("b.bin"), data) {
		t.Fatalf("b.bin mismatch")
	}
	if !bytes.Equal(read("dir/c.txt"), data[:1000]) {
		t.Fatalf("dir/c.txt mismatch")
	}
	if _, err := r.Open("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing err = %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		t.Fatalf("stat: %v", err)
	}
}
