package iox

import (
	"bytes"
	"io"
	"testing"
)

func TestIOXParity(t *testing.T) {
	src := []byte("0123456789abcdef")
	if got, err := ReadAll(NewReader(src)); err != nil || !bytes.Equal(got, src) {
		t.Fatalf("ReadAll: %q %v", got, err)
	}
	if got, err := ReadAll(LimitReader(NewReader(src), 5)); err != nil || string(got) != "01234" {
		t.Fatalf("LimitReader: %q %v", got, err)
	}
	sr := NewSectionReader(NewReader(src), 4, 6)
	if got, err := ReadAll(sr); err != nil || string(got) != "456789" {
		t.Fatalf("SectionReader: %q %v", got, err)
	}
	if EOF != io.EOF || ErrUnexpectedEOF != io.ErrUnexpectedEOF || ErrNoProgress != io.ErrNoProgress {
		t.Fatalf("error sentinels must match stdlib")
	}
	pr, pw := Pipe()
	go func() {
		_, _ = pw.Write([]byte("pipe"))
		_ = pw.Close()
	}()
	got, err := ReadAll(pr)
	if err != nil || string(got) != "pipe" {
		t.Fatalf("Pipe: %q %v", got, err)
	}
	var rb ioxReader = NewReader(src)
	var w io.Writer = &bytes.Buffer{}
	_ = rb
	_ = w
}

type ioxReader = Reader
