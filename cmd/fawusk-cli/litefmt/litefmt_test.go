package litefmt

import (
	"bytes"
	"errors"
	stdfmt "fmt"
	"testing"
)

func TestFormatParity(t *testing.T) {
	err := errors.New("boom")
	cases := []struct {
		format string
		args   []any
	}{
		{"plain", nil},
		{"%s %d %q %%", []any{"abc", 42, "q\"x"}},
		{"%12s|", []any{"ab"}},
		{"%12d|", []any{-5}},
		{"%v %s", []any{err, "ok"}},
	}
	for _, c := range cases {
		want := stdfmt.Sprintf(c.format, c.args...)
		got := Sprintf(c.format, c.args...)
		if got != want {
			t.Fatalf("format %q: got %q want %q", c.format, got, want)
		}
	}
	var buf bytes.Buffer
	Fprint(&buf, "a", "b", 1)
	if buf.String() != "ab1" {
		t.Fatalf("Fprint got %q", buf.String())
	}
	buf.Reset()
	Fprintln(&buf, "a", 2, "b")
	if buf.String() != "a 2 b\n" {
		t.Fatalf("Fprintln got %q", buf.String())
	}
	wrapped := Errorf("prefix: %w", err)
	if wrapped.Error() != "prefix: boom" || !errors.Is(wrapped, err) {
		t.Fatalf("Errorf wrap failed: %v", wrapped)
	}
}
