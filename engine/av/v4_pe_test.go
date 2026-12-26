package av

import (
	"encoding/binary"
	"testing"
)

func TestV4PEDirsAndFindings(t *testing.T) {
	pe := v2TestPE()
	pe = append(pe, make([]byte, 0x1200-len(pe))...)
	for i := 0x200; i < len(pe); i++ {
		pe[i] = byte(i)
	}
	dir := 0xC8
	binary.LittleEndian.PutUint32(pe[dir+2*8:], 0x1000)
	binary.LittleEndian.PutUint32(pe[dir+2*8+4:], 0x1000)
	binary.LittleEndian.PutUint32(pe[dir+10*8:], 0x1000)
	binary.LittleEndian.PutUint32(pe[dir+10*8+4:], 0x30)
	binary.LittleEndian.PutUint32(pe[0x200+24:], 0x1000)
	binary.LittleEndian.PutUint32(pe[dir+14*8:], 0x1000)
	binary.LittleEndian.PutUint32(pe[dir+14*8+4:], 0x48)
	r := avScanBytes(t, "v4pe.exe", pe, nil)
	for _, rule := range []string{"PE_RESOURCE_HIGH_ENTROPY", "PE_TLS_DIRECTORY"} {
		if !hasFinding(r, rule, "v4pe.exe", "") {
			t.Fatalf("missing %s: %+v", rule, r.Findings)
		}
	}
	an := r.Files[0].Analysis
	if an == nil || an.PE == nil || !an.PE.TLS || !an.PE.DotNet || an.PE.ResourceEntropy < 7.2 {
		t.Fatalf("PE v4 fields missing: %+v", an)
	}
}
