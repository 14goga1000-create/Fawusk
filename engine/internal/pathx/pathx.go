package pathx

// Pure zero-stdlib lexical path handling (Windows + Unix platform files).
// Only Abs uses sys.Getwd from the sys boundary seam.

// Separator is the OS-specific path separator (declared in platform_*.go).

// IsAbs reports whether path is absolute.
func IsAbs(path string) bool {
	if len(path) == 0 {
		return false
	}
	vol := volumeName(path)
	if isWindows {
		if volumeRooted(vol) {
			return true
		}
		if vol == "" || len(path) <= len(vol) {
			return false
		}
		return isSep(path[len(vol)])
	}
	return path[0] == Separator
}

// FromSlash replaces '/' with the OS separator.
func FromSlash(path string) string {
	if Separator == '/' {
		return path
	}
	b := []byte(path)
	for i := range b {
		if b[i] == '/' {
			b[i] = byte(Separator)
		}
	}
	return string(b)
}
