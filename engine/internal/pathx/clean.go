package pathx

func joinElems(elems []string) string {
	if len(elems) == 0 {
		return ""
	}
	n := len(elems) - 1
	for _, e := range elems {
		n += len(e)
	}
	b := make([]byte, 0, n)
	for i, e := range elems {
		if i > 0 {
			b = append(b, byte(Separator))
		}
		b = append(b, e...)
	}
	return string(b)
}

// Clean returns the shortest path name equivalent to path by purely lexical processing.
func Clean(path string) string {
	if path == "" {
		return "."
	}
	vol := volumeName(path)
	rest := path[len(vol):]
	rooted := len(rest) > 0 && isSep(rest[0])
	stack := make([]string, 0, 8)
	for i := 0; i < len(rest); {
		for i < len(rest) && isSep(rest[i]) {
			i++
		}
		if i >= len(rest) {
			break
		}
		j := i
		for j < len(rest) && !isSep(rest[j]) {
			j++
		}
		elem := rest[i:j]
		i = j
		switch elem {
		case ".":
		case "..":
			if len(stack) > 0 && stack[len(stack)-1] != ".." {
				stack = stack[:len(stack)-1]
			} else if !rooted && !volumeRooted(vol) {
				stack = append(stack, "..")
			}
		default:
			stack = append(stack, elem)
		}
	}
	if len(stack) == 0 {
		if rooted {
			return vol + string(Separator)
		}
		if vol != "" {
			if len(vol) == 2 && vol[1] == ':' {
				return vol + "."
			}
			return vol
		}
		return "."
	}
	out := vol
	if rooted {
		out += string(Separator)
	}
	return out + joinElems(stack)
}

// Base returns the last element of path.
func Base(path string) string {
	if path == "" {
		return "."
	}
	vol := volumeName(path)
	if len(path) == len(vol) && vol != "" {
		return string(Separator)
	}
	end := len(path)
	for end > len(vol) && isSep(path[end-1]) {
		end--
	}
	if end == len(vol) {
		return string(Separator)
	}
	start := end
	for start > len(vol) && !isSep(path[start-1]) {
		start--
	}
	return path[start:end]
}

// Dir returns all but the last element of path, cleaned.
func Dir(path string) string {
	if path == "" {
		return "."
	}
	vol := volumeName(path)
	if len(path) == len(vol) && vol != "" {
		return Clean(path)
	}
	i := len(path) - 1
	for i >= len(vol) && !isSep(path[i]) {
		i--
	}
	dir := Clean(path[:i+1])
	if dir == "" {
		return "."
	}
	return dir
}

// Ext returns the file name extension used by path.
func Ext(path string) string {
	for i := len(path) - 1; i >= 0 && !isSep(path[i]); i-- {
		if path[i] == '.' {
			return path[i:]
		}
	}
	return ""
}
