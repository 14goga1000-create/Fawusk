package av

import (
	"engine/v2/internal/bytex"
	"engine/v2/internal/contextx"
	"engine/v2/internal/strx"
)

func (a *avRun) scanContext(ctx contextx.Context, name string, data []byte, ext, kind string) error {
	isScript := avScriptLanguage(ext) != ""
	if kind != "text" && !isScript {
		return nil
	}
	var evidence []string
	strong, dl, ul := false, false, false
	pos, lines := 0, 0
	for pos < len(data) {
		if lines&1023 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		lines++
		rel := bytex.IndexByte(data[pos:], '\n')
		end, next := len(data), len(data)
		if rel >= 0 {
			end = pos + rel
			next = end + 1
		}
		line := data[pos:end]
		if len(line) > 1<<20 {
			line = line[:1<<20]
		}
		if len(line) > 0 {
			pre := avRulePrefilterAC != nil
			var mask uint64
			if pre {
				mask = avRulePrefilterAC.scanLineMask(line, true)
			}
			if !pre || mask != 0 {
				low := bytex.ToLower(line)
				for ri := range avTextCmdRules {
					if pre && len(avTextCmdRules[ri].any) > 0 && mask&(uint64(1)<<uint(ri)) == 0 {
						continue
					}
					if _, ok := avTextCmdRules[ri].match(low); ok {
						strong = true
						evidence = append(evidence, avTextCmdRules[ri].terms...)
					}
				}
				if isScript {
					if (!pre || mask&(uint64(1)<<avPrefilterBitDownload) != 0) && avScriptDownloadMatch(low) {
						dl = true
					}
					if (!pre || mask&(uint64(1)<<avPrefilterBitHTTP) != 0) && avURLMatch(low) {
						ul = true
					}
				}
			}
		}
		if next >= len(data) {
			break
		}
		pos = next
	}
	if isScript && dl && ul {
		strong = true
		evidence = append(evidence, "remote-download")
	}
	if strong {
		ev := avUniqueStrings(evidence)
		if len(ev) > 8 {
			ev = ev[:8]
		}
		detail := "high-risk command indicators: " + strx.Join(ev, ", ")
		if isScript {
			a.addWithMeta("high", "SCRIPT_CAPABILITY", name, detail, "malware", 45, avFindingMeta{Confidence: "high", Tags: []string{"script", "engine/internal/contextx", "lawo-av"}, Evidence: ev})
		} else if ext != ".md" && ext != ".go" {
			a.addWithMeta("medium", "HIGH_RISK_TEXT", name, detail, "review", 30, avFindingMeta{Confidence: "medium", Tags: []string{"text", "engine/internal/contextx", "lawo-av"}, Evidence: ev})
		}
	}
	return nil
}
