package av

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"regexp"
	"strings"
)

var avV2PDFObjRe = regexp.MustCompile(`(?m)\b\d+\s+\d+\s+obj\b`)

func avV2PDFNamePresent(low []byte, name string) bool {
	needle := []byte(name)
	from := 0
	for {
		i := bytes.Index(low[from:], needle)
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
	if len(b) < 4 || !bytes.Contains(b[:min(len(b), 1024)], []byte("%PDF-")) {
		return
	}
	low := bytes.ToLower(b)
	p := &avPDFAnalysis{}
	p.Objects = len(avV2PDFObjRe.FindAllIndex(b, 2048))
	p.JavaScript = avV2PDFNamePresent(low, "/javascript") || avV2PDFNamePresent(low, "/js")
	p.OpenAction = avV2PDFNamePresent(low, "/openaction")
	p.Launch = avV2PDFNamePresent(low, "/launch")
	p.XFA = avV2PDFNamePresent(low, "/xfa")
	p.EmbeddedFiles = bytes.Count(low, []byte("/embeddedfile"))
	var strongInds []string
	strong, embeddedPE, obf := false, false, false
	from, totalDecoded := 0, 0
	for count := 0; count < 64; count++ {
		rel := bytes.Index(b[from:], []byte("stream"))
		if rel < 0 {
			break
		}
		pos := from + rel
		if pos >= 3 && bytes.Equal(b[pos-3:pos], []byte("end")) {
			from = pos + 6
			continue
		}
		ds := pos + 6
		if ds < len(b) && b[ds] == '\r' {
			ds++
		}
		if ds < len(b) && b[ds] == '\n' {
			ds++
		} else {
			from = pos + 6
			continue
		}
		p.Streams++
		endRel := bytes.Index(b[ds:], []byte("endstream"))
		if endRel < 0 {
			break
		}
		de := ds + endRel
		from = de + 9
		raw := b[ds:de]
		dictStart := max(0, pos-512)
		dict := low[dictStart:pos]
		var data []byte
		if bytes.Contains(dict, []byte("flatedecode")) {
			if zr, err := zlib.NewReader(bytes.NewReader(raw)); err == nil {
				dec, _ := io.ReadAll(io.LimitReader(zr, int64(avV2MaxStageBytes)+1))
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
		dl := bytes.ToLower(data)
		if avV2PDFNamePresent(dl, "/javascript") || avV2PDFNamePresent(dl, "/js") {
			p.JavaScript = true
		}
		if avV2PDFNamePresent(dl, "/openaction") || avV2PDFNamePresent(dl, "/aa") {
			p.OpenAction = true
		}
		if avV2PDFNamePresent(dl, "/launch") {
			p.Launch = true
		}
		if avV2PDFNamePresent(dl, "/xfa") {
			p.XFA = true
		}
		if avV2PDFNamePresent(dl, "/embeddedfile") {
			p.EmbeddedFiles++
		}
		if avV2PDFNamePresent(dl, "/objstm") {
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
	if strong {
		p.ObfuscatedJS = true
		p.Signals = avV2AddSignal(p.Signals, "obfuscated_javascript")
		inds := avUniqueStrings(strongInds)
		a.addWithMeta("high", "PDF_OBFUSCATED_JAVASCRIPT", name,
			fmt.Sprintf("PDF decoded stream contains high-risk script indicators: %s", strings.Join(inds, ", ")),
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
