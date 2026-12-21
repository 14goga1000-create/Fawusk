package av

import (
	"context"
	"errors"
	"testing"
)

func TestCancelAndLimits(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, Input{Name: "x.txt", Data: []byte("hello")}, Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled scan error = %v", err)
	}
	if _, err := Scan(context.Background(), Input{Name: "x.txt", Data: []byte("12345")}, Options{MaxBytes: 4}); !errors.Is(err, ErrLimit) {
		t.Fatalf("MaxBytes error = %v", err)
	}
	if _, err := ParseSignatureDB([]byte(`{"version":9,"signatures":[]}`)); !errors.Is(err, ErrSignatureDB) {
		t.Fatalf("bad db version error = %v", err)
	}
}
