package av

import "testing"

func TestV3ELFNoSectionsAndPDFActiveContent(t *testing.T) {
	re := avScanBytes(t, "nosect.elf", v2TestELF(), nil)
	if !hasFinding(re, "ELF_NO_SECTION_HEADERS", "nosect.elf", "no section headers") || re.State != "review" {
		t.Fatalf("ELF no-sections finding missing: state=%s findings=%+v", re.State, re.Findings)
	}
	if re.Files[0].Analysis == nil || re.Files[0].Analysis.ELF == nil || !avV2HasSignal(re.Files[0].Analysis.ELF.Signals, "no_section_headers") || re.Files[0].Analysis.V3 == nil || !avV2HasSignal(re.Files[0].Analysis.V3.Indicators, "elf:no_section_headers") {
		t.Fatalf("ELF profile missing: %+v", re.Files[0].Analysis)
	}
	pdf := []byte("%PDF-1.7\n1 0 obj << /OpenAction 2 0 R /JavaScript true >> endobj\n%%EOF\n")
	r := avScanBytes(t, "active.pdf", pdf, nil)
	if !hasFinding(r, "PDF_ACTIVE_CONTENT", "active.pdf", "PDF active content") || r.State != "review" {
		t.Fatalf("PDF active finding missing: state=%s findings=%+v", r.State, r.Findings)
	}
	if r.Files[0].Analysis == nil || r.Files[0].Analysis.PDF == nil || !avV2HasSignal(r.Files[0].Analysis.PDF.Signals, "javascript") || !avV2HasSignal(r.Files[0].Analysis.V3.Indicators, "pdf:javascript") {
		t.Fatalf("PDF active profile missing: %+v", r.Files[0].Analysis)
	}
}
