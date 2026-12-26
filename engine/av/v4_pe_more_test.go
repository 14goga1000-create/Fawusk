package av

import (
	"encoding/binary"
	"testing"
)

func TestV4PEAnomalies(t *testing.T) {
	cert := v2TestPE()
	dir := 0xC8
	binary.LittleEndian.PutUint32(cert[dir+4*8:], 0x1000)
	binary.LittleEndian.PutUint32(cert[dir+4*8+4:], 0x10)
	rc := avScanBytes(t, "cert.exe", cert, nil)
	if !hasFinding(rc, "PE_CERTIFICATE_TABLE_INVALID", "cert.exe", "") {
		t.Fatalf("missing cert invalid: %+v", rc.Findings)
	}
	if a := rc.Files[0].Analysis; a == nil || a.PE == nil || !a.PE.Signed || len(a.PE.Anomalies) == 0 {
		t.Fatalf("cert fields missing: %+v", a)
	}

	oob := v2TestPE()
	binary.LittleEndian.PutUint32(oob[0x148+16:], 0x300)
	ro := avScanBytes(t, "oob.exe", oob, nil)
	if !hasFinding(ro, "PE_SECTION_OUT_OF_BOUNDS", "oob.exe", "") {
		t.Fatalf("missing section oob: %+v", ro.Findings)
	}

	virt := v2TestPE()
	binary.LittleEndian.PutUint32(virt[0x148+16:], 0)
	binary.LittleEndian.PutUint32(virt[0x148+8:], 0x200)
	rv := avScanBytes(t, "virtual.exe", virt, nil)
	if !hasFinding(rv, "PE_VIRTUAL_ONLY_EXEC_SECTION", "virtual.exe", "") {
		t.Fatalf("missing virtual only exec: %+v", rv.Findings)
	}
}
