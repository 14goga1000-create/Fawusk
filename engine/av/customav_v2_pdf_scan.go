package av

import "engine/v2/internal/bytex"

// avV2PDFScanStream inspects one decoded/raw PDF stream with bounded script
// stage extraction and command rules. The caller limits stream size/count and
// total decoded bytes.
func avV2PDFScanStream(data []byte) (js bool, inds []string, strong bool, pe bool) {
	if avV2PEHeader(data) {
		return false, []string{"embedded-pe"}, true, true
	}
	if !avV2LooksText(data) {
		return false, nil, false, false
	}
	low := bytex.ToLower(data)
	if avV2PDFNamePresent(low, "/javascript") || avV2PDFNamePresent(low, "/js") || avV2PDFNamePresent(low, "/openaction") {
		js = true
	}
	if ok, ii := avV2StageStrong(avV2Stage{encoding: "pdf-stream", text: data, depth: 1}); ok {
		strong = true
		inds = append(inds, ii...)
	}
	fl, _ := avV2ScriptIndicators(data)
	if anyBool(fl) {
		stages, _, _, _ := avV2ExtractStages(data, "javascript", fl)
		for _, st := range stages {
			if ok, ii := avV2StageStrong(st); ok {
				strong = true
				js = true
				inds = append(inds, "decoded-stage")
				inds = append(inds, ii...)
			}
		}
	}
	if len(inds) > 0 {
		strong = true
	}
	return js, avUniqueStrings(inds), strong, false
}
