package deflate

import (
	"testing"
)

func TestBeta11NilReaderWriter(t *testing.T) {
	if _, err := NewReader(nil); err == nil {
		t.Fatal("NewReader(nil) succeeded")
	}
	if _, err := NewZlibReader(nil); err == nil {
		t.Fatal("NewZlibReader(nil) succeeded")
	}
	if _, err := NewGzipReader(nil); err == nil {
		t.Fatal("NewGzipReader(nil) succeeded")
	}
	if n, err := NewReaderOptions(nil, ReaderOptions{}).Read(make([]byte, 8)); n != 0 || err == nil {
		t.Fatalf("NewReaderOptions(nil).Read = (%d, %v), want (0, error)", n, err)
	}
	if _, err := NewWriter(nil, Default); err == nil {
		t.Fatal("NewWriter(nil) succeeded")
	}
	if _, err := NewZlibWriter(nil, Default); err == nil {
		t.Fatal("NewZlibWriter(nil) succeeded")
	}
	if _, err := NewGzipWriter(nil, Default); err == nil {
		t.Fatal("NewGzipWriter(nil) succeeded")
	}
}
