package faw5

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenPathAndClose(t *testing.T) {
	src := t.TempDir()
	writeTestFile(t, src, "p.txt", []byte("path open"), 0644, time.Unix(1700000000, 0).UTC())
	var buf bytes.Buffer
	opts := DefaultOptions()
	if _, err := Pack(&buf, []string{src}, opts); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "a.faw")
	if err := os.WriteFile(p, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := Open(p, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	rc, err := a.Open(filepath.Base(src) + "/p.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	if err != nil || string(got) != "path open" {
		t.Fatalf("read %q err=%v", got, err)
	}
	if err := rc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Open(filepath.Base(src) + "/p.txt"); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("open after close err=%v", err)
	}
	if err := a.Verify(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("verify after close err=%v", err)
	}
	if _, err := Open(filepath.Join(t.TempDir(), "missing.faw"), OpenOptions{}); err == nil {
		t.Fatal("missing archive opened")
	}
}
