package errcore

import (
	"errors"
	"testing"
)

type wrapErr struct{ err error }

func (w wrapErr) Error() string { return "wrap: " + w.err.Error() }
func (w wrapErr) Unwrap() error { return w.err }

func TestNewAndIs(t *testing.T) {
	sentinel := New("sentinel")
	if sentinel.Error() != "sentinel" {
		t.Fatalf("message = %q", sentinel.Error())
	}
	if !Is(wrapErr{err: wrapErr{err: sentinel}}, sentinel) {
		t.Fatalf("nested Is failed")
	}
	if Is(New("sentinel"), sentinel) {
		t.Fatalf("distinct error must not match")
	}
	stdSentinel := errors.New("std")
	if !Is(wrapErr{err: stdSentinel}, stdSentinel) {
		t.Fatalf("stdlib sentinel wrap failed")
	}
	if Is(nil, sentinel) || !Is(nil, nil) {
		t.Fatalf("nil handling failed")
	}
}
