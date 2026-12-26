package fmtx

import (
	"fmt"
	"io"
)

// Stdlib-backed formatting seam: keeps exact fmt formatting while isolating
// call sites for a future zero-stdlib formatter.

func Sprintf(format string, a ...any) string { return fmt.Sprintf(format, a...) }

func Errorf(format string, a ...any) error { return fmt.Errorf(format, a...) }

func Fprintf(w io.Writer, format string, a ...any) (int, error) {
	return fmt.Fprintf(w, format, a...)
}

func Fprintln(w io.Writer, a ...any) (int, error) { return fmt.Fprintln(w, a...) }

func Fprint(w io.Writer, a ...any) (int, error) { return fmt.Fprint(w, a...) }
