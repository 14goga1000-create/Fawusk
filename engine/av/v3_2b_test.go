package av

import (
	"encoding/binary"
	"testing"
)

func TestV3PEOverlappingSectionsAndProfile(t *testing.T) {
	pe := v2TestPE()
	binary.LittleEndian.PutUint16(pe[0x46:], 2)
	copy(pe[0x170:0x198], pe[0x148:0x170])
	r := avScanBytes(t, "overlap.exe", pe, nil)
	if !hasFinding(r, "PE_OVERLAPPING_SECTIONS", "overlap.exe", "overlapping raw data") || r.State != "review" {
		t.Fatalf("overlap finding missing: state=%s findings=%+v", r.State, r.Findings)
	}
	an := r.Files[0].Analysis
	if an == nil || an.PE == nil || !avV2HasSignal(an.PE.Signals, "overlapping_sections") || an.V3 == nil || !avV2HasSignal(an.V3.Indicators, "pe:overlapping_sections") {
		t.Fatalf("overlap profile missing: %+v", an)
	}
}
