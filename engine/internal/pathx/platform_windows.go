//go:build windows

package pathx

const Separator = '\\'
const isWindows = true

func isSep(c byte) bool { return c == '\\' || c == '/' }

func letter(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func volumeName(path string) string {
	if len(path) >= 2 && letter(path[0]) && path[1] == ':' {
		return path[:2]
	}
	if len(path) >= 2 && isSep(path[0]) && isSep(path[1]) {
		if len(path) >= 4 && (path[2] == '?' || path[2] == '.') && isSep(path[3]) {
			// Device path: find the next separator after the device name.
			i := 4
			for i < len(path) && !isSep(path[i]) {
				i++
			}
			if i < len(path) {
				return path[:i]
			}
			return path
		}
		i := 2
		for i < len(path) && !isSep(path[i]) {
			i++
		}
		if i == 2 || i >= len(path) {
			return ""
		}
		i++
		for i < len(path) && !isSep(path[i]) {
			i++
		}
		return path[:i]
	}
	return ""
}

func volumeRooted(vol string) bool {
	return len(vol) >= 2 && isSep(vol[0]) && isSep(vol[1])
}

func equalVolume(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if foldASCII(a[i]) != foldASCII(b[i]) {
			return false
		}
	}
	return true
}

func foldASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}
