package av

func avV2FindChrSeq(data []byte, limit int) [][2]int {
	var out [][2]int
	pos := 0
	for pos < len(data) && len(out) < limit {
		matched := false
		for i := pos; i < len(data); i++ {
			end, _, _, ok := avV2ParseChrTokenAt(data, i)
			if !ok {
				continue
			}
			count := 1
			cur := end
			j := end
			for j < len(data) {
				k := j
				for k < len(data) && avIsRegexSpace(data[k]) {
					k++
				}
				if k >= len(data) || (data[k] != '&' && data[k] != '+') {
					break
				}
				k++
				for k < len(data) && avIsRegexSpace(data[k]) {
					k++
				}
				nx, _, _, ok2 := avV2ParseChrTokenAt(data, k)
				if !ok2 {
					break
				}
				count++
				j = nx
				cur = nx
			}
			if count >= 4 {
				out = append(out, [2]int{i, cur})
				pos = cur
				matched = true
				break
			}
		}
		if !matched {
			break
		}
	}
	return out
}

func avV2FindStrRev(data []byte, limit int) [][]byte {
	var out [][]byte
	pos := 0
	const key = "strreverse"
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
			for j < len(data) && data[j] != '"' && data[j] != '\'' && j-st <= 512 {
				j++
			}
			if j-st < 4 || j-st > 512 || j >= len(data) || (data[j] != '"' && data[j] != '\'') {
				continue
			}
			cap := data[st:j]
			j++
			for j < len(data) && avIsRegexSpace(data[j]) {
				j++
			}
			if j >= len(data) || data[j] != ')' {
				continue
			}
			out = append(out, cap)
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
