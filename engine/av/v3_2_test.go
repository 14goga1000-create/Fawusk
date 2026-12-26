package av

import (
	"encoding/binary"
	"testing"
)

func TestV3PEAntiEvasionAndPDFEncrypted(t *testing.T) {
	pe := v2TestPE()
	binary.LittleEndian.PutUint32(pe[0x58+16:], 0x6000)
	r := avScanBytes(t, "entry.exe", pe, nil)
	if !hasFinding(r, "PE_ENTRY_OUTSIDE_SECTIONS", "entry.exe", "outside all sections") || r.State != "review" {
		t.Fatalf("entry-outside finding missing: state=%s findings=%+v", r.State, r.Findings)
	}
	if r.Files[0].Analysis == nil || r.Files[0].Analysis.PE == nil || !avV2HasSignal(r.Files[0].Analysis.PE.Signals, "entry_outside_sections") {
		t.Fatalf("entry-outside signal missing: %+v", r.Files[0].Analysis)
	}
	pdf := []byte("%PDF-1.7\n1 0 obj << /Encrypt 5 0 R >> endobj\n%%EOF\n")
	rp := avScanBytes(t, "crypt.pdf", pdf, nil)
	if !hasFinding(rp, "PDF_ENCRYPTED_CONTENT", "crypt.pdf", "PDF is encrypted") || rp.State != "review" {
		t.Fatalf("encrypted PDF finding missing: state=%s findings=%+v", rp.State, rp.Findings)
	}
	if rp.Files[0].Analysis == nil || rp.Files[0].Analysis.PDF == nil || !avV2HasSignal(rp.Files[0].Analysis.PDF.Signals, "encrypted") {
		t.Fatalf("encrypted PDF signal missing: %+v", rp.Files[0].Analysis)
	}
}
