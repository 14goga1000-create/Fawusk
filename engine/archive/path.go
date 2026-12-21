package archive

import (
	"path/filepath"
	"strings"
)

func trimSlash(p string) string {
	for len(p) > 0 && p[len(p)-1] == '/' {
		p = p[:len(p)-1]
	}
	return p
}

// ValidatePath checks that an archive path is a clean relative slash path
// safe to extract on Windows and Unix.
func ValidatePath(p string) error {
	return validatePath(p, MaxPathLen)
}

func validatePath(p string, maxLen int) error {
	if p == "" || len(p) > maxLen || len(p) > MaxPathLen {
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
	parts := strings.Split(p, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || len(part) > 255 {
			return ErrUnsafePath
		}
		if strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") {
			return ErrUnsafePath
		}
		base := part
		if i := strings.IndexByte(base, '.'); i >= 0 {
			base = base[:i]
		}
		base = strings.ToUpper(strings.TrimRight(base, " ."))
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
	return strings.Map(func(r rune) rune {
		switch r {
		case '⁰':
			return '0'
		case '¹':
			return '1'
		case '²':
			return '2'
		case '³':
			return '3'
		case '⁴':
			return '4'
		case '⁵':
			return '5'
		case '⁶':
			return '6'
		case '⁷':
			return '7'
		case '⁸':
			return '8'
		case '⁹':
			return '9'
		}
		return r
	}, s)
}

func safeJoin(root, archivePath string) (string, error) {
	if err := ValidatePath(archivePath); err != nil {
		return "", err
	}
	target := filepath.Join(root, filepath.FromSlash(archivePath))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", ErrUnsafePath
	}
	return target, nil
}
