package zstd

import (
	"errors"
	"io"
	"testing"
)

type beta11ShortWriter struct {
	allow int
}

func (w *beta11ShortWriter) Write(p []byte) (int, error) {
	if len(p) > 0 && w.allow > 0 {
		w.allow--
		return len(p), nil
	}
	return len(p) / 2, nil
}

func TestBeta11EncoderShortWrite(t *testing.T) {
	for _, allow := range []int{0, 2} {
		w := &beta11ShortWriter{allow: allow}
		e, err := NewWriter(w, EncodeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Close(); !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("allow=%d: Close short write err = %v, want io.ErrShortWrite", allow, err)
		}
	}
}
