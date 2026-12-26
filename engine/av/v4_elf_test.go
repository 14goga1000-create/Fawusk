package av

import (
	"encoding/binary"
	"testing"
)

func TestV4ELFExecStack(t *testing.T) {
	elf := v2TestELF()
	binary.LittleEndian.PutUint16(elf[56:], 2)
	ph2 := elf[64+56:]
	binary.LittleEndian.PutUint32(ph2[0:], 0x6474e551)
	binary.LittleEndian.PutUint32(ph2[4:], 1)
	r := avScanBytes(t, "execstack.elf", elf, nil)
	if !hasFinding(r, "ELF_EXEC_STACK", "execstack.elf", "") {
		t.Fatalf("missing ELF_EXEC_STACK: %+v", r.Findings)
	}
	an := r.Files[0].Analysis
	if an == nil || an.ELF == nil || !avV2HasSignal(an.ELF.Signals, "exec_stack") {
		t.Fatalf("exec_stack signal missing: %+v", an)
	}
	clean := v2TestELF()
	rc := avScanBytes(t, "nostack.elf", clean, nil)
	if hasFinding(rc, "ELF_EXEC_STACK", "nostack.elf", "") {
		t.Fatalf("unexpected ELF_EXEC_STACK")
	}
}
