package av

func avV2FindFromB64(data []byte, limit int) [][]byte {
	var out [][]byte
	pos := 0
	const key = "frombase64string"
	for pos < len(data) && len(out) < limit {
		matched := false
		for i := pos; i+len(key) <= len(data); i++ {
			if !avFoldAt(data, i, key) {
				continue
			}
			j := i + len(key)
			for j < len(data) && avIsRegexSpace(data[j]) {
				j++
			}
			if j >= len(data) || data[j] != '(' {
				continue
			}
			j++
			for j < len(data) && avIsRegexSpace(data[j]) {
				j++
			}
			if j >= len(data) || (data[j] != '"' && data[j] != '\'') {
				continue
			}
			j++
			st := j
			for j < len(data) && avIsB64Byte(data[j]) {
				j++
			}
			if j-st < 12 {
				continue
			}
			eq := 0
			for j < len(data) && data[j] == '=' && eq < 2 {
				j++
				eq++
			}
			if j >= len(data) || (data[j] != '"' && data[j] != '\'') {
				continue
			}
			cap := data[st:j]
			pos = j + 1
			out = append(out, cap)
			matched = true
			break
		}
		if !matched {
			break
		}
	}
	return out
}

func avV2FindB64Blobs(data []byte, limit int) [][2]int {
	var out [][2]int
	pos := 0
	for pos < len(data) && len(out) < limit {
		i := pos
		for i < len(data) && !avIsB64Byte(data[i]) {
			i++
		}
		if i >= len(data) {
			break
		}
		j := i
		for j < len(data) && avIsB64Byte(data[j]) {
			j++
		}
		if j-i >= 32 {
			eq := 0
			for j < len(data) && data[j] == '=' && eq < 2 {
				j++
				eq++
			}
			out = append(out, [2]int{i, j})
			pos = j
		} else {
			pos = j
		}
	}
	return out
}
