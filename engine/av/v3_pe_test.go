package av

import "testing"

func TestV3PEOverlayAndSuspiciousImports(t *testing.T) {
	pe := v2TestPE()
	state := uint32(0x12345678)
	for i := 0; i < 8192; i++ {
		state = state*1664525 + 1013904223
		pe = append(pe, byte(state>>24))
	}
	r := avScanBytes(t, "overlay.exe", pe, nil)
	if r.Files[0].Analysis == nil || r.Files[0].Analysis.PE == nil || !avV2HasSignal(r.Files[0].Analysis.PE.Signals, "overlay_high_entropy") {
		t.Fatalf("overlay analysis missing: %+v", r.Files[0].Analysis)
	}
	if !hasFinding(r, "PE_OVERLAY_HIGH_ENTROPY", "overlay.exe", "high-entropy PE overlay") || r.State != "review" {
		t.Fatalf("overlay finding missing: state=%s findings=%+v", r.State, r.Findings)
	}
	if r.Files[0].Analysis.V3 == nil || r.Files[0].Analysis.V3.MaxWindowEntropy <= 0 {
		t.Fatalf("v3 entropy metadata missing: %+v", r.Files[0].Analysis.V3)
	}
	susp := avV3PESuspiciousImports([]string{"URLDownloadToFileW", "kernel32.dll", "CreateRemoteThread"})
	if len(susp) != 2 || susp[0] != "urldownloadtofile" || susp[1] != "createremotethread" {
		t.Fatalf("suspicious imports helper: %v", susp)
	}
}
