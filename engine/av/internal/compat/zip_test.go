package compat

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

func TestCompatZipVectors(t *testing.T) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("<doc>hello</doc>"))
	if _, err := zw.Create("dir/"); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := OpenZip(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := zr.Files()
	if len(files) != 2 {
		t.Fatalf("want 2 entries, got %d", len(files))
	}
	seen := 0
	for _, f := range files {
		if f.IsDir() {
			seen++
			continue
		}
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, _ := io.ReadAll(rc)
			_ = rc.Close()
			if string(data) != "<doc>hello</doc>" {
				t.Fatalf("unexpected payload %q", data)
			}
			seen += 10
		}
	}
	if seen != 11 {
		t.Fatalf("unexpected entries seen=%d", seen)
	}
	if _, err := OpenZip(bytes.NewReader([]byte("not a zip")), 9); err == nil {
		t.Fatalf("expected error on invalid zip")
	}
}
