package av

import (
	"engine/v2/internal/bytex"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/strx"
)

// analyzeScriptsV2 decodes bounded obfuscation stages without executing them
// and feeds decoded text through the same contextual command rules. A finding
// is emitted only when a decoded stage contains a high-risk command
// combination, a download command plus URL, or a PE payload.
func (a *avRun) analyzeScriptsV2(name string, b []byte, ext string) (*avScriptAnalysis, bool) {
	lang := avScriptLanguage(ext)
	if lang == "" {
		return nil, false
	}
	an := &avScriptAnalysis{Language: lang}
	flags, any := avV2ScriptIndicators(b)
	if !any {
		return an, false
	}
	stages, blobs, total, truncated := avV2ExtractStages(b, lang, flags)
	an.EncodedBlobs = blobs
	an.Stages = len(stages)
	an.DecodedBytes = total
	an.Truncated = truncated
	if len(stages) == 0 {
		return an, false
	}
	var firstStrong *avV2Stage
	var indicators []string
	for i := range stages {
		enc := stages[i].encoding
		seen := false
		for _, old := range an.Encodings {
			if old == enc {
				seen = true
				break
			}
		}
		if !seen {
			an.Encodings = append(an.Encodings, enc)
		}
		strong, inds := avV2StageStrong(stages[i])
		if strong {
			indicators = append(indicators, inds...)
			if firstStrong == nil {
				cp := stages[i]
				firstStrong = &cp
			}
		}
	}
	if len(stages) >= 2 {
		a.addWithMeta("medium", "SCRIPT_MULTISTAGE_OBFUSCATION", name,
			fmtx.Sprintf("%s uses %d decoded obfuscation stages (%d blobs, %d bytes)", lang, len(stages), blobs, total),
			"review", 30, avFindingMeta{Confidence: "medium", Stage: "decoded:multi", Tags: []string{"v3", "script", "obfuscation"}})
	}
	if firstStrong == nil {
		return an, false
	}
	indicators = avUniqueStrings(indicators)
	an.Suspicious = indicators
	detail := fmtx.Sprintf("%s decoded stage %d (%s) contains high-risk indicators: %s", lang, firstStrong.depth, firstStrong.encoding, strx.Join(indicators, ", "))
	a.addWithMeta("high", "SCRIPT_OBFUSCATED_STAGE", name, detail, "malware", 55, avFindingMeta{
		Confidence: "high", Stage: fmtx.Sprintf("decoded:%d", firstStrong.depth),
		Tags: []string{"obfuscation", "decoded-stage", "v2"},
	})
	return an, true
}

func avUniqueStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func avV2LooksText(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	printable := 0
	for _, c := range b {
		if c == '\n' || c == '\r' || c == '\t' || (c >= 0x20 && c < 0x7f) {
			printable++
		}
	}
	return printable*4 >= len(b)*3
}

func avV2StageAllowed(b []byte) bool {
	if len(b) < 8 || len(b) > avV2MaxStageBytes {
		return false
	}
	return avV2LooksText(b) || avV2PEHeader(b)
}

func avV2PEHeader(b []byte) bool {
	return len(b) >= 0x40 && b[0] == 'M' && b[1] == 'Z' && bytex.Contains(b[:min(len(b), 4096)], []byte("PE\x00\x00"))
}
