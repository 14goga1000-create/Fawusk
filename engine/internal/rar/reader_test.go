package rar

import (
	"bytes"
	"io"
	"os"
	"testing"
)

// quirkyReader returns data in small chunks, interleaves empty reads and
// reports io.EOF together with the final bytes.
type quirkyReader struct {
	data  []byte
	pos   int
	chunk int
	odd   bool
}

func (q *quirkyReader) Read(p []byte) (int, error) {
	q.odd = !q.odd
	if q.odd {
		return 0, nil
	}
	if q.pos >= len(q.data) {
		return 0, io.EOF
	}
	n := q.chunk
	if n > len(p) {
		n = len(p)
	}
	if n > len(q.data)-q.pos {
		n = len(q.data) - q.pos
	}
	copy(p, q.data[q.pos:q.pos+n])
	q.pos += n
	if q.pos >= len(q.data) {
		return n, io.EOF
	}
	return n, nil
}

func TestNewReaderQuirkySource(t *testing.T) {
	want := map[string][]byte{
		"notes.txt":       []byte(noteText),
		"docs/Readme.txt": []byte(readmeText),
		"data.bin":        dataPattern(256, 64),
	}
	for _, chunk := range []int{1, 3, 7, 64} {
		raw, err := os.ReadFile(testdata("rar5-lz.rar"))
		if err != nil {
			t.Fatal(err)
		}
		rd, err := NewReader(&quirkyReader{data: raw, chunk: chunk}, Options{BufferSize: 40})
		if err != nil {
			t.Fatalf("chunk %d: NewReader: %v", chunk, err)
		}
		entries := readAllEntries(t, rd)
		rd.Close()
		if len(entries) != 4 {
			t.Fatalf("chunk %d: got %d entries, want 4", chunk, len(entries))
		}
		for _, e := range entries {
			if e.err != nil {
				t.Fatalf("chunk %d: %s: %v", chunk, e.hdr.Name, e.err)
			}
			if exp, ok := want[e.hdr.Name]; ok && !bytes.Equal(e.data, exp) {
				t.Errorf("chunk %d: %s data mismatch", chunk, e.hdr.Name)
			}
		}
	}
}
