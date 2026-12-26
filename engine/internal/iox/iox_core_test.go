package iox

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func TestIOXCoreEdges(t *testing.T) {
	src := []byte("0123456789")
	buf := make([]byte, 4)
	if n, err := ReadFull(NewReader(src[:2]), buf); n != 2 || err != ErrUnexpectedEOF {
		t.Fatalf("ReadFull short: %d %v", n, err)
	}
	sr := NewSectionReader(NewReader(src), 3, 4)
	got, err := ReadAll(sr)
	if err != nil || string(got) != "3456" {
		t.Fatalf("SectionReader: %q %v", got, err)
	}
	if _, err := NewSectionReader(NewReader(src), 2, 3).ReadAt(make([]byte, 1), -1); err != EOF {
		t.Fatalf("negative ReadAt err = %v", err)
	}
	if n, err := sr.Seek(0, 2); n != 4 || err != nil {
		t.Fatalf("Seek end: %d %v", n, err)
	}
	if _, err := sr.Seek(0, 9); err == nil {
		t.Fatalf("invalid whence should fail")
	}
	pr, pw := Pipe()
	done := make(chan error, 1)
	go func() {
		_, werr := pw.Write([]byte("abcdef"))
		done <- werr
	}()
	small := make([]byte, 2)
	if n, err := pr.Read(small); n != 2 || err != nil || string(small) != "ab" {
		t.Fatalf("pipe partial read: %d %v %q", n, err, small)
	}
	_ = pr.Close()
	select {
	case werr := <-done:
		if !errors.Is(werr, ErrClosedPipe) {
			t.Fatalf("blocked writer err = %v", werr)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("writer stayed blocked after reader close")
	}
	pr2, pw2 := Pipe()
	boom := errors.New("boom")
	go func() {
		_, _ = pw2.Write([]byte("xy"))
		_ = pw2.CloseWithError(boom)
	}()
	all, err := ReadAll(pr2)
	if string(all) != "xy" || !errors.Is(err, boom) {
		t.Fatalf("pipe CloseWithError: %q %v", all, err)
	}
	var _ = bytes.Equal
}
