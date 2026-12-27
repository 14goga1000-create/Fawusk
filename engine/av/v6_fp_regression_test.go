package av

import (
	"encoding/binary"
	"testing"
)

func TestFPFixesRegression(t *testing.T) {
	pe := v2TestPE()
	dir := 0xC8
	binary.LittleEndian.PutUint32(pe[dir+10*8:], 0x1000)
	binary.LittleEndian.PutUint32(pe[dir+10*8+4:], 0x30)
	for i := 0; i < 4; i++ {
		pe[0x200+24+i] = 0
	}
	if r := avScanBytes(t, "tls0.exe", pe, nil); hasFinding(r, "PE_TLS_DIRECTORY", "tls0.exe", "") {
		t.Fatal("TLS directory without callbacks flagged")
	}

	two := append(v2TestPE(), []byte("IsDebuggerPresent CheckRemoteDebuggerPresent")...)
	if r := avScanBytes(t, "ad2.exe", two, nil); hasFinding(r, "PE_ANTI_DEBUG_CHAIN", "ad2.exe", "") {
		t.Fatal("anti-debug chain flagged with only two markers")
	}
	three := append(v2TestPE(), []byte("IsDebuggerPresent CheckRemoteDebuggerPresent NtQueryInformationProcess")...)
	if r := avScanBytes(t, "ad3.exe", three, nil); !hasFinding(r, "PE_ANTI_DEBUG_CHAIN", "ad3.exe", "") {
		t.Fatalf("anti-debug chain missing with three markers: %+v", r.Findings)
	}

	cmd := []byte("powershell -enc SQBFAFgA")
	for _, name := range []string{"notes.md", "notes.go"} {
		if r := avScanBytes(t, name, cmd, nil); hasFinding(r, "HIGH_RISK_TEXT", name, "") {
			t.Fatalf("HIGH_RISK_TEXT false positive on %s", name)
		}
	}
	if r := avScanBytes(t, "x.ps1", cmd, nil); !hasFinding(r, "SCRIPT_CAPABILITY", "x.ps1", "") {
		t.Fatalf("SCRIPT_CAPABILITY missing on ps1: %+v", r.Findings)
	}
}
