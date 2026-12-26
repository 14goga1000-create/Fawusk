package fmtx

import (
	"bytes"
	"fmt"
	"testing"
)

func TestFormatParity(t *testing.T) {
	cases := []struct {
		format string
		args   []any
	}{
		{"%s %d %x %X %t %c %q", []any{"abc", 123, 255, 255, true, 'Ж', "a\"b"}},
		{"%v %+v %.2f %08d", []any{[]int{1, 2}, struct{ A int }{3}, 1.234, -7}},
		{"no args", nil},
	}
	for _, c := range cases {
		if got, want := Sprintf(c.format, c.args...), fmt.Sprintf(c.format, c.args...); got != want {
			t.Fatalf("Sprintf %q: got %q want %q", c.format, got, want)
		}
		if got, want := Errorf(c.format, c.args...).Error(), fmt.Errorf(c.format, c.args...).Error(); got != want {
			t.Fatalf("Errorf %q: got %q want %q", c.format, got, want)
		}
		var gb, wb bytes.Buffer
		Fprintf(&gb, c.format, c.args...)
		fmt.Fprintf(&wb, c.format, c.args...)
		Fprintln(&gb, c.args...)
		fmt.Fprintln(&wb, c.args...)
		Fprint(&gb, c.args...)
		fmt.Fprint(&wb, c.args...)
		if gb.String() != wb.String() {
			t.Fatalf("writer funcs mismatch: %q vs %q", gb.String(), wb.String())
		}
	}
}
