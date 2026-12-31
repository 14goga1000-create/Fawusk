package av

import (
	"encoding/binary"
	"runtime"
	"testing"
)

func TestV11ELFProgramHeaderOffsetOverflowNoPanic(t *testing.T) {
	b := v2TestELF()
	binary.LittleEndian.PutUint64(b[32:], ^uint64(0)) // e_phoff
	binary.LittleEndian.PutUint16(b[54:], 56)         // e_phentsize
	binary.LittleEndian.PutUint16(b[56:], 1)          // e_phnum
	r := avScanBytes(t, "overflow_phoff.elf", b, nil)
	if len(r.Files) != 1 {
		t.Fatalf("files=%d", len(r.Files))
	}
	an := r.Files[0].Analysis
	if an == nil || an.ELF == nil {
		t.Fatalf("missing ELF analysis: %+v", an)
	}
	if an.ELF.Segments != 0 || an.ELF.RWX {
		t.Fatalf("wrapped phoff parsed segments: %+v", an.ELF)
	}
}

func TestV11ELFInterpSizeOverflowNoPanic(t *testing.T) {
	b := v2TestELF()
	ph := b[64:]
	binary.LittleEndian.PutUint32(ph[0:], 3)           // PT_INTERP
	binary.LittleEndian.PutUint32(ph[4:], 4)           // R
	binary.LittleEndian.PutUint64(ph[8:], 1)           // p_offset
	binary.LittleEndian.PutUint64(ph[32:], ^uint64(0)) // p_filesz
	binary.LittleEndian.PutUint16(b[56:], 1)           // e_phnum
	r := avScanBytes(t, "overflow_interp.elf", b, nil)
	if len(r.Files) != 1 {
		t.Fatalf("files=%d", len(r.Files))
	}
	an := r.Files[0].Analysis
	if an == nil || an.ELF == nil {
		t.Fatalf("missing ELF analysis: %+v", an)
	}
	if len(an.ELF.Interp) > 256 {
		t.Fatalf("interp exceeds bound: len=%d", len(an.ELF.Interp))
	}
}

func v11MaliciousCFB() []byte {
	b := make([]byte, 131072)
	copy(b[:8], avV2OLEMagic)
	binary.LittleEndian.PutUint16(b[24:], 0x3E)
	binary.LittleEndian.PutUint16(b[26:], 4)
	binary.LittleEndian.PutUint16(b[28:], 0xFFFE)
	binary.LittleEndian.PutUint16(b[30:], 16) // 64 KiB sectors
	binary.LittleEndian.PutUint16(b[32:], 6)
	binary.LittleEndian.PutUint32(b[44:], 65536) // numFAT
	binary.LittleEndian.PutUint32(b[48:], 0)     // dirStart
	binary.LittleEndian.PutUint32(b[56:], 4096)
	binary.LittleEndian.PutUint32(b[60:], 0xFFFFFFFE)
	binary.LittleEndian.PutUint32(b[64:], 0)
	binary.LittleEndian.PutUint32(b[68:], 0) // difatStart
	binary.LittleEndian.PutUint32(b[72:], 0)
	for i := 0; i < 109; i++ {
		binary.LittleEndian.PutUint32(b[76+i*4:], 0)
	}
	return b
}

func TestV11CFBRejectsHugeFATNoOOM(t *testing.T) {
	b := v11MaliciousCFB()
	if c, ok := avV2CFBOpen(b); ok || c != nil {
		t.Fatalf("malformed CFB accepted: %+v", c)
	}
	var m1, m2 runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m1)
	for i := 0; i < 32; i++ {
		if c, ok := avV2CFBOpen(b); ok || c != nil {
			t.Fatalf("malformed CFB accepted on call %d", i)
		}
	}
	runtime.ReadMemStats(&m2)
	if delta := m2.TotalAlloc - m1.TotalAlloc; delta > 1<<20 {
		t.Fatalf("rejected CFB allocated %d bytes for 32 opens", delta)
	}
	r := avScanBytes(t, "malicious.doc", b, nil)
	if len(r.Files) != 1 {
		t.Fatalf("files=%d", len(r.Files))
	}
	an := r.Files[0].Analysis
	if an == nil || an.Office == nil || an.Office.Kind != "ole" {
		t.Fatalf("missing OLE office analysis: %+v", an)
	}
}

func TestV11CFBRejectsDuplicateFATSector(t *testing.T) {
	b := v2TestCFB("x")
	binary.LittleEndian.PutUint32(b[44:], 2)
	binary.LittleEndian.PutUint32(b[76+4:], 0)
	if c, ok := avV2CFBOpen(b); ok || c != nil {
		t.Fatalf("duplicate FAT sector accepted: %+v", c)
	}
}

func TestV11CFBRejectsDIFATLoop(t *testing.T) {
	b := v2TestCFB("x")
	binary.LittleEndian.PutUint32(b[44:], 2)
	for i := 0; i < 109; i++ {
		binary.LittleEndian.PutUint32(b[76+i*4:], 0xFFFFFFFF)
	}
	binary.LittleEndian.PutUint32(b[68:], 1)
	binary.LittleEndian.PutUint32(b[72:], 8)
	sec1 := b[2*512:]
	for i := 0; i < 128; i++ {
		binary.LittleEndian.PutUint32(sec1[4*i:], 0xFFFFFFFF)
	}
	binary.LittleEndian.PutUint32(sec1[127*4:], 1)
	if c, ok := avV2CFBOpen(b); ok || c != nil {
		t.Fatalf("DIFAT loop accepted: %+v", c)
	}
}
