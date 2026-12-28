package av

import (
	"engine/v2/internal/bytex"
	"engine/v2/internal/deflate"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/iox"
	"engine/v2/internal/strx"
)

func avV2PDFNamePresent(low []byte, name string) bool {
	needle := []byte(name)
	from := 0
	for {
		i := bytex.Index(low[from:], needle)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(needle)
		if end >= len(low) || !avV2PDFNameByte(low[end]) {
			return true
		}
		from = i + 1
	}
}

func avV2PDFNameByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

func avV2AddSignal(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

func avV2HasSignal(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func avAnalyzePDFv2(a *avRun, name string, b []byte, an *avFileAnalysis) {
	if a.stopCtx() {
		return
	}
	if len(b) < 4 || !bytex.Contains(b[:min(len(b), 1024)], []byte("%PDF-")) {
		return
	}
	p := &avPDFAnalysis{}
	p.Objects = avV2CountPDFObjects(b, 2048)
	if avV2PDFMarkNames(b, p) {
		p.Signals = avV2AddSignal(p.Signals, "object_stream")
	}
	if avV2ContainsFold(b, "/encrypt") {
		p.Signals = avV2AddSignal(p.Signals, "encrypted")
	}
	var strongInds []string
	strong, embeddedPE, obf := false, false, false
	from, totalDecoded := 0, 0
	for count := 0; count < 64; count++ {
		rel := bytex.Index(b[from:], []byte("stream"))
		if rel < 0 {
			break
		}
		pos := from + rel
		if pos >= 3 && bytex.Equal(b[pos-3:pos], []byte("end")) {
			from = pos + 6
			continue
		}
		ds := pos + 6
		if ds < len(b) && b[ds] == '\r' {
			ds++
			if ds < len(b) && b[ds] == '\n' {
				ds++
			}
		} else if ds < len(b) && b[ds] == '\n' {
			ds++
		} else {
			from = pos + 6
			continue
		}
		p.Streams++
		endRel := bytex.Index(b[ds:], []byte("endstream"))
		if endRel < 0 {
			break
		}
		de := ds + endRel
		from = de + 9
		raw := b[ds:de]
		dictStart := max(0, pos-512)
		dict := b[dictStart:pos]
		var data []byte
		if avV2ContainsFold(dict, "flatedecode") {
			if zr, err := deflate.NewZlibReader(iox.NewReader(raw)); err == nil {
				dec, _ := iox.ReadAll(iox.LimitReader(zr, int64(avV2MaxStageBytes)+1))
				_ = zr.Close()
				if len(dec) > avV2MaxStageBytes {
					dec = dec[:avV2MaxStageBytes]
				}
				if len(dec) > 0 {
					p.DecodedStream++
					data = dec
				}
			}
		} else if len(raw) <= avV2MaxStageBytes {
			data = raw
		}
		if len(data) == 0 || totalDecoded >= avV2MaxDecodedTotal {
			continue
		}
		totalDecoded += len(data)
		if avV2PDFMarkNames(data, p) {
			p.Signals = avV2AddSignal(p.Signals, "object_stream")
		}
		if a.stopCtx() {
			break
		}
		js, inds, s, pe := avV2PDFScanStream(data)
		if js {
			p.JavaScript = true
		}
		if pe {
			embeddedPE = true
		}
		if s {
			strong = true
			strongInds = append(strongInds, inds...)
			if avV2HasSignal(inds, "decoded-stage") {
				obf = true
			}
		}
	}
	if p.JavaScript {
		p.Signals = avV2AddSignal(p.Signals, "javascript")
	}
	if p.OpenAction {
		p.Signals = avV2AddSignal(p.Signals, "open_action")
	}
	if p.Launch {
		p.Signals = avV2AddSignal(p.Signals, "launch")
	}
	if p.EmbeddedFiles > 0 {
		p.Signals = avV2AddSignal(p.Signals, "embedded_file")
	}
	if p.XFA {
		p.Signals = avV2AddSignal(p.Signals, "xfa")
	}
	if p.DecodedStream > 0 {
		p.Signals = avV2AddSignal(p.Signals, "decoded_stream")
	}
	if p.XFA && strong {
		p.Signals = avV2AddSignal(p.Signals, "xfa_script")
	}
	if avV2HasSignal(p.Signals, "encrypted") {
		a.addWithMeta("medium", "PDF_ENCRYPTED_CONTENT", name,
			"PDF is encrypted (stream contents may be opaque)", "review", 20,
			avFindingMeta{Confidence: "medium", Stage: "encrypted", Tags: []string{"v3", "pdf", "encrypted"}})
	}
	if p.JavaScript || p.OpenAction || p.Launch || p.EmbeddedFiles > 0 || p.XFA {
		a.addWithMeta("medium", "PDF_ACTIVE_CONTENT", name,
			fmtx.Sprintf("PDF active content: javascript=%v open_action=%v launch=%v embedded_files=%d xfa=%v", p.JavaScript, p.OpenAction, p.Launch, p.EmbeddedFiles, p.XFA),
			"review", 15, avFindingMeta{Confidence: "medium", Stage: "active-content", Tags: []string{"v3", "pdf", "active-content"}})
	}
	if p.JavaScript && p.OpenAction {
		a.addWithMeta("medium", "PDF_JS_OPENACTION", name,
			"PDF JavaScript plus OpenAction auto-execution chain",
			"review", 35, avFindingMeta{Confidence: "medium", Stage: "active-content", Tags: []string{"v5", "pdf", "javascript", "openaction"}})
	}
	if strong {
		p.ObfuscatedJS = true
		p.Signals = avV2AddSignal(p.Signals, "obfuscated_javascript")
		inds := avUniqueStrings(strongInds)
		a.addWithMeta("high", "PDF_OBFUSCATED_JAVASCRIPT", name,
			fmtx.Sprintf("PDF decoded stream contains high-risk script indicators: %s", strx.Join(inds, ", ")),
			"malware", 50, avFindingMeta{Confidence: "high", Stage: "decoded:pdf-stream", Tags: []string{"v2", "pdf", "javascript"}})
	}
	if embeddedPE {
		p.Signals = avV2AddSignal(p.Signals, "embedded_pe")
		a.addWithMeta("high", "PDF_EMBEDDED_EXECUTABLE", name,
			"PDF stream contains an embedded PE header", "malware", 55,
			avFindingMeta{Confidence: "high", Stage: "decoded:pdf-stream", Tags: []string{"v2", "pdf", "embedded-pe"}})
	}
	_ = obf
	an.PDF = p
}
