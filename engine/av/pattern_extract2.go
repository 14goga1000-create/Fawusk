package av

func avV2FindFromChar(data []byte, limit int) [][]byte {
	var out [][]byte
	pos := 0
	const key = "fromcharcode"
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
			st := j
			for j < len(data) {
				c := data[j]
				if avIsDigitByte(c) || c == ',' || avIsRegexSpace(c) {
					j++
					continue
				}
				break
			}
			if j-st < 10 || j >= len(data) || data[j] != ')' {
				continue
			}
			out = append(out, data[st:j])
			pos = j + 1
			matched = true
			break
		}
		if !matched {
			break
		}
	}
	return out
}
