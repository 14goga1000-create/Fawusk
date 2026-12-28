package pefmt

import (
	"io"
	"testing"
)

type beta11EOFReaderAt struct{ b []byte }

func (r beta11EOFReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= int64(len(r.b)) {
		return 0, io.EOF
	}
	n := copy(p, r.b[off:])
	if int64(off)+int64(n) == int64(len(r.b)) {
		return n, io.EOF
	}
	return n, nil
}

func TestBeta11ReadExactEOFWithFullRead(t *testing.T) {
	p := make([]byte, 4)
	if !readExact(beta11EOFReaderAt{b: []byte{1, 2, 3, 4}}, 0, p) {
		t.Fatal("readExact rejected n==len(p) with EOF")
	}
}
