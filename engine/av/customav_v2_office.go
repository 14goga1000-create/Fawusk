package av

import (
	"engine/v2/internal/bytex"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/strx"
)

var avV2OfficeAutoExec = []string{"autoopen", "auto_open", "autoexec", "workbook_open", "document_open", "workbook_activate", "document_new"}
var avV2OfficeCalls = []string{"wscript.shell", "createobject", "powershell", "urlmon", "urldownloadtofile", "downloadstring", "winhttp", "xmlhttp", "adodb.stream", "shellexecute", "shell ", "wscript"}

func avV2OfficeExt(ext string) bool {
	switch ext {
	case ".docx", ".docm", ".dotx", ".dotm", ".xlsx", ".xlsm", ".xltx", ".xltm", ".xlam",
		".pptx", ".pptm", ".potx", ".potm", ".ppsx", ".ppsm", ".doc", ".xls", ".ppt":
		return true
	}
	return false
}

func avV2FoldContains(data []byte, word string) bool {
	if word == "" || len(data) == 0 {
		return false
	}
	for i := 0; i+len(word) <= len(data); i++ {
		ok := true
		for j := 0; j < len(word); j++ {
			c := data[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != word[j] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	if len(data) >= len(word)*2 {
		for i := 0; i+len(word)*2 <= len(data); i++ {
			ok := true
			for j := 0; j < len(word); j++ {
				if data[i+2*j+1] != 0 {
					ok = false
					break
				}
				c := data[i+2*j]
				if c >= 'A' && c <= 'Z' {
					c += 'a' - 'A'
				}
				if c != word[j] {
					ok = false
					break
				}
			}
			if ok {
				return true
			}
		}
	}
	return false
}

func avV2OfficeScanMacro(data []byte) (auto bool, calls []string) {
	for _, w := range avV2OfficeAutoExec {
		if avV2FoldContains(data, w) {
			auto = true
			break
		}
	}
	for _, w := range avV2OfficeCalls {
		if avV2FoldContains(data, w) {
			calls = append(calls, strx.TrimSpace(w))
		}
	}
	return auto, avUniqueStrings(calls)
}
func avAnalyzeOfficeV2(a *avRun, name string, b []byte, ext string, an *avFileAnalysis) {
	if a.stopCtx() || !avV2OfficeExt(ext) || len(b) == 0 {
		return
	}
	p := &avOfficeAnalysis{}
	embeddedPE := false
	switch {
	case bytex.HasPrefix(b, []byte("PK\x03\x04")):
		p.Kind = "ooxml"
		if !avV2OfficeOOXML(a.ctx, b, p, &embeddedPE) {
			p.Signals = avV2AddSignal(p.Signals, "zip_prefix")
		}
	case len(b) >= 8 && bytex.Equal(b[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}):
		p.Kind = "ole"
		auto, calls := avV2OfficeScanMacro(b)
		if ca, cc := avV2CFBScanMacros(a.ctx, b); ca || len(cc) > 0 {
			auto = auto || ca
			calls = append(calls, cc...)
		}
		p.AutoExec = auto
		p.SuspiciousCalls = avUniqueStrings(append(p.SuspiciousCalls, calls...))
		p.ActiveX = avV2FoldContains(b, "activex")
		p.Macros = auto || len(calls) > 0 || avV2FoldContains(b, "vbaproject") || avV2FoldContains(b, "macros")
	default:
		return
	}
	if p.Macros {
		p.Signals = avV2AddSignal(p.Signals, "macros")
	}
	if p.AutoExec {
		p.Signals = avV2AddSignal(p.Signals, "auto_exec")
	}
	if p.ExternalTargets > 0 {
		p.Signals = avV2AddSignal(p.Signals, "external_targets")
	}
	if p.EmbeddedObjects > 0 {
		p.Signals = avV2AddSignal(p.Signals, "embedded_objects")
	}
	if p.ActiveX {
		p.Signals = avV2AddSignal(p.Signals, "activex")
	}
	an.Office = p
	if p.AutoExec && len(p.SuspiciousCalls) > 0 {
		a.addWithMeta("high", "OFFICE_MACRO_AUTOEXEC", name,
			fmtx.Sprintf("macro auto-exec with suspicious calls: %s", strx.Join(p.SuspiciousCalls, ", ")),
			"malware", 50, avFindingMeta{Confidence: "high", Stage: "macro", Tags: []string{"v2", "office", "vba", "autoexec"}})
	}
	if p.Macros && p.AutoExec && (p.ExternalTargets > 0 || len(p.SuspiciousCalls) > 0) {
		a.addWithMeta("medium", "OFFICE_MACRO_EXTERNAL_CHAIN", name,
			fmtx.Sprintf("macro auto-exec chain: external_targets=%d suspicious_calls=%d", p.ExternalTargets, len(p.SuspiciousCalls)),
			"review", 40, avFindingMeta{Confidence: "medium", Stage: "macro", Tags: []string{"v5", "office", "macro", "chain"}})
	}
	if p.Macros && p.ExternalTargets > 0 {
		a.addWithMeta("medium", "OFFICE_MACRO_EXTERNAL", name,
			fmtx.Sprintf("macros with %d external relationship target(s)", p.ExternalTargets),
			"review", 30, avFindingMeta{Confidence: "medium", Stage: "macro", Tags: []string{"v2", "office", "external"}})
	}
	if embeddedPE {
		a.addWithMeta("high", "OFFICE_EMBEDDED_EXECUTABLE", name,
			"Office embedded object contains a PE header", "malware", 55,
			avFindingMeta{Confidence: "high", Stage: "embedded", Tags: []string{"v2", "office", "embedded-pe"}})
	}
	if avV2HasSignal(p.Signals, "dde") {
		a.addWithMeta("high", "OFFICE_DDE_EXECUTION", name,
			"Office document contains DDE/DDEAUTO field instruction", "malware", 45,
			avFindingMeta{Confidence: "high", Stage: "dde", Tags: []string{"v3", "office", "dde"}})
	}
}
