package engine

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

type beta11ShortWriter struct {
	written int
	allow   int
}

func (w *beta11ShortWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if w.allow > 0 {
		w.allow--
		w.written += len(p)
		return len(p), nil
	}
	n := len(p) / 2
	w.written += n
	return n, nil
}

func beta11Container(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := Compress(&buf, bytes.NewReader(data), Options{BlockSize: 1024, Workers: 1}); err != nil {
		t.Fatal(err)
	}
	return append([]byte(nil), buf.Bytes()...)
}

func TestBeta11FawengReadAllShortWrite(t *testing.T) {
	data := bytes.Repeat([]byte("alpha-beta-"), 400)
	arc := beta11Container(t, data)
	idx, err := OpenIndexed(bytes.NewReader(arc), int64(len(arc)))
	if err != nil {
		t.Fatal(err)
	}
	w := &beta11ShortWriter{}
	total, err := idx.ReadAllContext(context.Background(), w)
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("ReadAllContext short write err = %v, want io.ErrShortWrite", err)
	}
	if total != uint64(w.written) || total >= uint64(len(data)) {
		t.Fatalf("ReadAllContext total = %d, written = %d, raw = %d", total, w.written, len(data))
	}
}

func TestBeta11FawengExtractShortWrite(t *testing.T) {
	data := bytes.Repeat([]byte("gamma-delta-"), 400)
	arc := beta11Container(t, data)
	idx, err := OpenIndexed(bytes.NewReader(arc), int64(len(arc)))
	if err != nil {
		t.Fatal(err)
	}
	w := &beta11ShortWriter{}
	n, err := idx.ExtractContext(context.Background(), w, 0, idx.TotalRaw())
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("ExtractContext short write err = %v (n=%d), want io.ErrShortWrite", err, n)
	}
}

func TestBeta11FawengWriterShortWrite(t *testing.T) {
	w := &beta11ShortWriter{}
	wr, err := NewWriter(w, Options{BlockSize: 1024, Workers: 1})
	if !errors.Is(err, io.ErrShortWrite) {
		if wr != nil {
			_ = wr.Abort()
		}
		t.Fatalf("NewWriter header short write err = %v, want io.ErrShortWrite", err)
	}
	w = &beta11ShortWriter{allow: 1}
	wr, err = NewWriter(w, Options{BlockSize: 1024, Workers: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wr.Write([]byte("payload")); err != nil {
		t.Fatal(err)
	}
	if err := wr.Close(); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("Close short write err = %v, want io.ErrShortWrite", err)
	}
}

func TestBeta11FawengNilArgs(t *testing.T) {
	var buf bytes.Buffer
	if err := Compress(&buf, nil, Options{BlockSize: 1024, Workers: 1}); err == nil {
		t.Fatal("Compress(nil src) succeeded")
	}
	arc := beta11Container(t, []byte("data"))
	if err := Decompress(nil, bytes.NewReader(arc)); err == nil {
		t.Fatal("Decompress(nil dst) succeeded")
	}
}
