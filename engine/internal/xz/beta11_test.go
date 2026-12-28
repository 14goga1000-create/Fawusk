package xz

import "testing"

func TestBeta11NilXZReader(t *testing.T) {
	if _, err := NewReader(nil); err == nil {
		t.Fatal("NewReader(nil) succeeded")
	}
	if _, err := NewReaderOptions(nil, Options{}); err == nil {
		t.Fatal("NewReaderOptions(nil) succeeded")
	}
}
