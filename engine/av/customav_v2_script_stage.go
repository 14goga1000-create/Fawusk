package av

import "engine/v2/internal/bytex"

// avV2StageStrong examines one decoded stage with the same contextual command
// rules and script download+URL logic used for top-level files, plus an
// embedded PE check. It never executes decoded content.
func avV2StageStrong(st avV2Stage) (bool, []string) {
	if avV2PEHeader(st.text) {
		return true, []string{"embedded-pe"}
	}
	if !avV2LooksText(st.text) {
		return false, nil
	}
	low := bytex.ToLower(st.text)
	var inds []string
	download, url := false, false
	n := len(low)
	for start := 0; start < n; {
		end := start
		for end < n && low[end] != '\n' {
			end++
		}
		line := low[start:end]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if len(line) > 0 {
			var mask uint64
			ready := false
			if avRulePrefilterAC != nil {
				mask = avRulePrefilterAC.scanLineMask(line, false)
				ready = true
			}
			for ri := range avTextCmdRules {
				rule := &avTextCmdRules[ri]
				if ready && len(rule.any) > 0 && mask&(uint64(1)<<uint(ri)) == 0 {
					continue
				}
				if _, ok := rule.match(line); ok {
					for _, t := range rule.terms {
						inds = append(inds, "cmd:"+t)
					}
				}
			}
			if (!ready || mask&(uint64(1)<<avPrefilterBitDownload) != 0) && avScriptDownloadMatch(line) {
				download = true
			}
			if (!ready || mask&(uint64(1)<<avPrefilterBitHTTP) != 0) && avURLMatch(line) {
				url = true
			}
		}
		start = end + 1
	}
	if download && url {
		inds = append(inds, "remote-download")
	}
	inds = avUniqueStrings(inds)
	if len(inds) > 0 {
		if len(inds) > 8 {
			inds = inds[:8]
		}
		return true, inds
	}
	return false, nil
}

// avV2PlainTextThreat is a lower-confidence check for decoded stages that are
// not tied to a script extension (for example PDF JavaScript or VBA payloads).
func avV2PlainTextThreat(text []byte) (bool, []string) {
	if avV2PEHeader(text) {
		return true, []string{"embedded-pe"}
	}
	if !avV2LooksText(text) {
		return false, nil
	}
	return avV2StageStrong(avV2Stage{encoding: "decoded", text: text, depth: 1})
}
