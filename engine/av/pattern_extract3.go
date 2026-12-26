package av

func avV2ParseChrTokenAt(data []byte, pos int) (end, tokStart, tokEnd int, ok bool) {
	if !avFoldAt(data, pos, "chr") {
		return 0, 0, 0, false
	}
	j := pos + 3
	for j < len(data) && avIsRegexSpace(data[j]) {
		j++
	}
	if j >= len(data) || data[j] != '(' {
		return 0, 0, 0, false
	}
	j++
	for j < len(data) && avIsRegexSpace(data[j]) {
		j++
	}
	st := j
	if j < len(data) && data[j] == '&' {
		j++
		if j >= len(data) || (data[j] != 'h' && data[j] != 'H') {
			return 0, 0, 0, false
		}
		j++
		hs := j
		for j < len(data) && avIsHexByte(data[j]) {
			j++
		}
		if j == hs {
			return 0, 0, 0, false
		}
	} else if j < len(data) && (data[j] == 'h' || data[j] == 'H') {
		j++
		hs := j
		for j < len(data) && avIsHexByte(data[j]) {
			j++
		}
		if j == hs {
			return 0, 0, 0, false
		}
	} else {
		for j < len(data) && avIsDigitByte(data[j]) {
			j++
		}
		if j == st {
			return 0, 0, 0, false
		}
	}
	te := j
	for j < len(data) && avIsRegexSpace(data[j]) {
		j++
	}
	if j >= len(data) || data[j] != ')' {
		return 0, 0, 0, false
	}
	return j + 1, st, te, true
}
