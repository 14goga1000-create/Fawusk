package av

// Hand-written bounded scanners replacing the built-in command/URL regexps.
// All inputs are lowercase bytes (callers lowercase before matching). Each
// matcher mirrors the previous RE2 pattern semantics for acceptance and
// leftmost match start.

func avHasPrefixAt(low []byte, i int, s string) bool {
	if i < 0 || i+len(s) > len(low) {
		return false
	}
	for k := 0; k < len(s); k++ {
		if low[i+k] != s[k] {
			return false
		}
	}
	return true
}

func avWordBoundaryAfterIndex(low []byte, end int) bool {
	return end >= len(low) || !avIsWordByte(low[end])
}

func avMatchAt(low []byte, i int, prefix string, exeOpt bool, maxWin int, needles []string, needBoundary bool, wsOnly bool) bool {
	offsets := [2]int{0}
	count := 1
	if exeOpt && avHasPrefixAt(low, i+len(prefix), ".exe") {
		offsets[1] = 4
		count = 2
	}
	for oi := 0; oi < count; oi++ {
		pos := i + len(prefix) + offsets[oi]
		maxStart := len(low) - 1
		if maxWin >= 0 && pos+maxWin < maxStart {
			maxStart = pos + maxWin
		}
		for j := pos; j <= maxStart; j++ {
			if low[j] == '\n' {
				break
			}
			for _, nd := range needles {
				if j+len(nd) > len(low) {
					continue
				}
				if avHasPrefixAt(low, j, nd) && (!needBoundary || avWordBoundaryAfterIndex(low, j+len(nd))) {
					return true
				}
			}
		}
	}
	return false
}

func avRuleWindowMatch(prefixes []string, exeOpt bool, maxWin int, needles []string, needBoundary bool) func([]byte) (int, bool) {
	return func(low []byte) (int, bool) {
		for i := 0; i < len(low); i++ {
			for _, p := range prefixes {
				if avHasPrefixAt(low, i, p) && avMatchAt(low, i, p, exeOpt, maxWin, needles, needBoundary, false) {
					return i, true
				}
			}
		}
		return 0, false
	}
}

func avMatchShadowCopyDelete(low []byte) (int, bool) {
	for i := 0; i < len(low); i++ {
		if avHasPrefixAt(low, i, "vssadmin") {
			start := i + len("vssadmin")
			count := 0
			end := start
			if avHasPrefixAt(low, start, ".exe") {
				end = start + 4
				count++
			}
			for tries := 0; tries < count+1; tries++ {
				pos := end
				if tries == count {
					pos = start
				}
				limit := pos + 40
				if limit > len(low) {
					limit = len(low)
				}
				for j := pos; j < limit; j++ {
					if low[j] == '\n' {
						break
					}
					if !avHasPrefixAt(low, j, "delete") {
						continue
					}
					k := j + len("delete")
					ws := k
					for k < len(low) && avIsRegexSpace(low[k]) {
						k++
					}
					if k == ws {
						continue
					}
					if avHasPrefixAt(low, k, "shadows") {
						return i, true
					}
				}
			}
		}
		if avHasPrefixAt(low, i, "shadowcopy") {
			k := i + len("shadowcopy")
			ws := k
			for k < len(low) && avIsRegexSpace(low[k]) {
				k++
			}
			if k > ws && avHasPrefixAt(low, k, "delete") {
				return i, true
			}
		}
	}
	return 0, false
}

func avMatchRegAddRun(low []byte) (int, bool) {
	for i := 0; i < len(low); i++ {
		if !avHasPrefixAt(low, i, "reg") {
			continue
		}
		offsets := [2]int{0}
		count := 1
		if avHasPrefixAt(low, i+3, ".exe") {
			offsets[1] = 4
			count = 2
		}
		for oi := 0; oi < count; oi++ {
			j := i + 3 + offsets[oi]
			ws := j
			for j < len(low) && avIsRegexSpace(low[j]) {
				j++
			}
			if j == ws || !avHasPrefixAt(low, j, "add") {
				continue
			}
			j += 3
			for k := j; k < len(low) && low[k] != '\n'; k++ {
				if avHasPrefixAt(low, k, `\currentversion\run`) && avWordBoundaryAfterIndex(low, k+len(`\currentversion\run`)) {
					return i, true
				}
			}
		}
	}
	return 0, false
}

func avMatchOfficePayload(low []byte) (int, bool) {
	prefixes := []string{"createobject", "comobject"}
	needles := []string{"wscript.shell", "shell.application", "scripting.filesystemobject", "msxml2.serverxmlhttp"}
	for i := 0; i < len(low); i++ {
		for _, p := range prefixes {
			if !avHasPrefixAt(low, i, p) {
				continue
			}
			j := i + len(p)
			for j < len(low) && avIsRegexSpace(low[j]) {
				j++
			}
			if j >= len(low) || low[j] != '(' {
				continue
			}
			j++
			for j < len(low) && avIsRegexSpace(low[j]) {
				j++
			}
			if j >= len(low) || (low[j] != '"' && low[j] != '\'') {
				continue
			}
			j++
			for _, nd := range needles {
				if avHasPrefixAt(low, j, nd) {
					return i, true
				}
			}
		}
	}
	return 0, false
}

func avMatchWordList(words []string) func([]byte) (int, bool) {
	return func(low []byte) (int, bool) {
		for i := 0; i < len(low); i++ {
			for _, w := range words {
				if avHasPrefixAt(low, i, w) && avWordBoundaryBeforeIndex(low, i) && avWordBoundaryAfterIndex(low, i+len(w)) {
					return i, true
				}
			}
		}
		return 0, false
	}
}

func avWordBoundaryBeforeIndex(low []byte, i int) bool {
	return i <= 0 || !avIsWordByte(low[i-1])
}

func avScriptDownloadMatch(low []byte) bool {
	for i := 0; i < len(low); i++ {
		c := low[i]
		switch c {
		case 'c', 'w':
			if !avWordBoundaryBeforeIndex(low, i) {
				continue
			}
			if avHasPrefixAt(low, i, "curl") || avHasPrefixAt(low, i, "wget") {
				j := i + 4
				if avHasPrefixAt(low, j, ".exe") {
					j += 4
				}
				if j < len(low) && (low[j] == ' ' || low[j] == '\t') {
					return true
				}
			}
			if c == 'c' && avWordBoundaryBeforeIndex(low, i) && avHasPrefixAt(low, i, "certutil") {
				if avMatchAt(low, i, "certutil", true, 40, []string{"-urlcache"}, true, false) {
					return true
				}
			}
		case 'i':
			if avWordBoundaryBeforeIndex(low, i) {
				for _, w := range []string{"invoke-webrequest", "invoke-restmethod", "start-bitstransfer"} {
					if avHasPrefixAt(low, i, w) && avWordBoundaryAfterIndex(low, i+len(w)) {
						return true
					}
				}
				if avHasPrefixAt(low, i, "iwr") {
					j := i + 3
					if j < len(low) && (low[j] == ' ' || low[j] == '\t') {
						return true
					}
				}
			}
		case 'n':
			if avHasPrefixAt(low, i, "net.webclient") && avWordBoundaryAfterIndex(low, i+len("net.webclient")) {
				return true
			}
		case 'b':
			if avWordBoundaryBeforeIndex(low, i) && avHasPrefixAt(low, i, "bitsadmin") {
				if avMatchAt(low, i, "bitsadmin", true, 24, []string{"/transfer"}, true, false) {
					return true
				}
			}
		case 's':
			if avWordBoundaryBeforeIndex(low, i) && avHasPrefixAt(low, i, "start-bitstransfer") &&
				avWordBoundaryAfterIndex(low, i+len("start-bitstransfer")) {
				return true
			}
		}
	}
	return false
}

func avURLMatch(data []byte) bool {
	for i := 0; i+7 <= len(data); i++ {
		if !avFoldAt(data, i, "http") {
			continue
		}
		j := i + 4
		if j < len(data) && data[j] == 's' {
			j++
		}
		if j+2 >= len(data) || data[j] != ':' || data[j+1] != '/' || data[j+2] != '/' {
			continue
		}
		j += 3
		if j >= len(data) || !avIsURLAlnum(data[j]) {
			continue
		}
		runStart := j
		for j < len(data) && avIsURLHostByte(data[j]) {
			j++
		}
		for k := runStart + 2; k < j; k++ {
			if data[k] != '.' {
				continue
			}
			letters := 0
			for m := k + 1; m < len(data) && letters < 2; m++ {
				if !avIsASCIIAlpha(data[m]) {
					break
				}
				letters++
			}
			if letters >= 2 {
				return true
			}
		}
	}
	return false
}

func avIsASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func avIsURLAlnum(c byte) bool {
	return avIsASCIIAlpha(c) || (c >= '0' && c <= '9')
}

func avIsURLHostByte(c byte) bool {
	return avIsURLAlnum(c) || c == '.' || c == '-'
}

func avV2CountPDFObjects(b []byte, limit int) int {
	count := 0
	for i := 0; i < len(b) && count < limit; {
		if !avIsDigitByte(b[i]) || (i > 0 && avIsWordByte(b[i-1])) {
			i++
			continue
		}
		j := i
		for j < len(b) && avIsDigitByte(b[j]) {
			j++
		}
		ws := j
		for j < len(b) && avIsRegexSpace(b[j]) {
			j++
		}
		if j == ws {
			i++
			continue
		}
		d2 := j
		for j < len(b) && avIsDigitByte(b[j]) {
			j++
		}
		if j == d2 {
			i++
			continue
		}
		ws = j
		for j < len(b) && avIsRegexSpace(b[j]) {
			j++
		}
		if j == ws || j+3 > len(b) || b[j] != 'o' || b[j+1] != 'b' || b[j+2] != 'j' {
			i++
			continue
		}
		if j+3 < len(b) && avIsWordByte(b[j+3]) {
			i++
			continue
		}
		count++
		i = j + 3
	}
	return count
}
