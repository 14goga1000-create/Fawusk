package engine

import (
	"bytes"
	"errors"
	"testing"
)

func TestBeta11ZstdWriteAfterClose(t *testing.T) {
	var buf bytes.Buffer
	e, err := NewZstdWriter(&buf, ZstdEncodeOptions{Level: ZstdFastest})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Write([]byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if n, err := e.Write([]byte("second")); !errors.Is(err, errZstdClosed) || n != 0 {
		t.Fatalf("Write after Close = (%d, %v), want (0, %v)", n, err, errZstdClosed)
	}
}
