package av

func avV2FindPSEnc(data []byte, limit int) [][]byte {
	var out [][]byte
	pos := 0
	for pos < len(data) && len(out) < limit {
		matched := false
		for i := pos; i < len(data); i++ {
			if data[i] != '-' {
				continue
			}
			plen := 0
			switch {
			case avFoldAt(data, i, "-encodedcommand"):
				plen = len("-encodedcommand")
			case avFoldAt(data, i, "-enc"):
				plen = len("-enc")
			case avFoldAt(data, i, "-ec"):
				plen = len("-ec")
			case avFoldAt(data, i, "-e"):
				plen = len("-e")
			default:
				continue
			}
			j := i + plen
			ws := j
			for j < len(data) && avIsRegexSpace(data[j]) {
				j++
			}
			if j == ws {
				continue
			}
			if j < len(data) && (data[j] == '"' || data[j] == '\'') {
				j++
			}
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
			out = append(out, data[st:j])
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
