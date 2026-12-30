package safepath

import (
	"engine/v2/internal/errcore"
	"engine/v2/internal/strx"
)

// MaxPathLen is the maximum accepted archive path length.
const MaxPathLen = 4096

// ErrUnsafePath reports an archive path that is unsafe to extract.
var ErrUnsafePath = errcore.New("fawarc: unsafe path")

// ValidatePath checks that an archive path is a clean relative slash path
// safe to extract on Windows and Unix.
func ValidatePath(p string) error {
	return ValidatePathMax(p, MaxPathLen)
}

// ValidatePathMax checks path against an explicit maximum length.
func ValidatePathMax(p string, maxLen int) error {
	if p == "" || maxLen <= 0 || len(p) > maxLen || len(p) > MaxPathLen {
		return ErrUnsafePath
	}
	if p[0] == '/' || p[len(p)-1] == '/' {
		return ErrUnsafePath
	}
	for i := 0; i < len(p); i++ {
		c := p[i]
		if c < 0x20 || c == 0x7f || c == '\\' || c == ':' {
			return ErrUnsafePath
		}
	}
	parts := strx.Split(p, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || len(part) > 255 {
			return ErrUnsafePath
		}
		if strx.HasSuffix(part, " ") || strx.HasSuffix(part, ".") {
			return ErrUnsafePath
		}
		base := part
		if i := strx.IndexByte(base, '.'); i >= 0 {
			base = base[:i]
		}
		base = strx.ToUpper(strx.TrimRight(base, " ."))
		base = normalizeSuperscriptDigits(base)
		switch base {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$",
			"COM0", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
			"LPT0", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
			return ErrUnsafePath
		}
	}
	return nil
}

func normalizeSuperscriptDigits(s string) string {
	return strx.Map(func(r rune) rune {
		switch r {
		case '\u2070':
			return '0'
		case '\u00b9':
			return '1'
		case '\u00b2':
			return '2'
		case '\u00b3':
			return '3'
		case '\u2074':
			return '4'
		case '\u2075':
			return '5'
		case '\u2076':
			return '6'
		case '\u2077':
			return '7'
		case '\u2078':
			return '8'
		case '\u2079':
			return '9'
		}
		return r
	}, s)
}
