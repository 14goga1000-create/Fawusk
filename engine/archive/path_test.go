package archive

import (
	"errors"
	"testing"
)

func TestPathValidation(t *testing.T) {
	bad := []string{"", "/abs", "a/../b", "../x", "a//b", "a/./b", `a\b`, "C:/x", "a:b", "con", "NUL.txt", "aux", "com1", "LPT9.log", "a /b", "a./b", "a\x00b", "a\nb", "a/ /b", "a/..",
		"CON .txt", "CON  .txt", "COM¹.txt", "COM¹", "LPT².log", "CONIN$", "CONOUT$", "a/COM1 .txt", "COM1 .txt", "COM0.txt", "LPT0", "COM².txt", "CONIN$.txt", "CONOUT$ .log"}
	for _, p := range bad {
		if err := ValidatePath(p); !errors.Is(err, ErrUnsafePath) {
			t.Fatalf("ValidatePath(%q) = %v, want ErrUnsafePath", p, err)
		}
	}
	good := []string{"a", "a/b.txt", ".git/config", "docs/файл.txt", "a.b.c/x-y_z", "COM10", "conference/notes.md"}
	for _, p := range good {
		if err := ValidatePath(p); err != nil {
			t.Fatalf("ValidatePath(%q) = %v", p, err)
		}
	}
}
