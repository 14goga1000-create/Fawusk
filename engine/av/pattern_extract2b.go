package av

func avV2FindHexEsc(data []byte, limit int) [][2]int {
	var out [][2]int
	pos := 0
	for pos < len(data) && len(out) < limit {
		i := pos
		matched := false
		for i+3 < len(data) {
			if data[i] != '\\' || data[i+1] != 'x' || !avIsHexByte(data[i+2]) || !avIsHexByte(data[i+3]) {
				i++
				continue
			}
			start := i
			count := 0
			for i+3 < len(data) && data[i] == '\\' && data[i+1] == 'x' && avIsHexByte(data[i+2]) && avIsHexByte(data[i+3]) {
				i += 4
				count++
			}
			if count >= 8 {
				out = append(out, [2]int{start, i})
				pos = i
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

func avV2FindPctEsc(data []byte, limit int) [][2]int {
	var out [][2]int
	pos := 0
	for pos < len(data) && len(out) < limit {
		matched := false
		for i := pos; i < len(data); i++ {
			if data[i] != '%' {
				continue
			}
			j := i
			count := 0
			for j+5 < len(data) && data[j] == '%' && data[j+1] == 'u' &&
				avIsHexByte(data[j+2]) && avIsHexByte(data[j+3]) && avIsHexByte(data[j+4]) && avIsHexByte(data[j+5]) {
				j += 6
				count++
			}
			if count < 4 {
				j = i
				count = 0
				for j+2 < len(data) && data[j] == '%' && avIsHexByte(data[j+1]) && avIsHexByte(data[j+2]) {
					j += 3
					count++
				}
				if count < 8 {
					continue
				}
			}
			out = append(out, [2]int{i, j})
			pos = j
			matched = true
			break
		}
		if !matched {
			break
		}
	}
	return out
}
