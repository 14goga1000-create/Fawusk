package av

import (
	"encoding/binary"
	"testing"
)

func v2TestPE() []byte {
	b := make([]byte, 0x400)
	copy(b[0:], "MZ")
	binary.LittleEndian.PutUint32(b[0x3c:], 0x40)
	copy(b[0x40:], "PE\x00\x00")
	coff := b[0x44:]
	binary.LittleEndian.PutUint16(coff[0:], 0x8664) // amd64
	binary.LittleEndian.PutUint16(coff[2:], 1)
	binary.LittleEndian.PutUint16(coff[16:], 0xF0) // PE32+ optional header
	binary.LittleEndian.PutUint16(coff[18:], 0x0022)
	opt := b[0x58:]
	binary.LittleEndian.PutUint16(opt[0:], 0x20B)
	binary.LittleEndian.PutUint32(opt[16:], 0x1000) // entry point
	binary.LittleEndian.PutUint64(opt[24:], 0x140000000)
	binary.LittleEndian.PutUint32(opt[32:], 0x1000)
	binary.LittleEndian.PutUint32(opt[36:], 0x200)
	binary.LittleEndian.PutUint32(opt[56:], 0x2000) // SizeOfImage
	binary.LittleEndian.PutUint32(opt[60:], 0x200)  // SizeOfHeaders
	binary.LittleEndian.PutUint16(opt[68:], 3)
	binary.LittleEndian.PutUint32(opt[108:], 16)
	sec := b[0x58+0xF0:]
	copy(sec[0:], ".upx0")
	binary.LittleEndian.PutUint32(sec[8:], 0x200)
	binary.LittleEndian.PutUint32(sec[12:], 0x1000)
	binary.LittleEndian.PutUint32(sec[16:], 0x200)
	binary.LittleEndian.PutUint32(sec[20:], 0x200)
	binary.LittleEndian.PutUint32(sec[36:], 0xA0000020) // exec|write
	for i := 0; i < 0x200; i++ {
		b[0x200+i] = byte(i)
	}
	return b
}

func v2TestELF() []byte {
	b := make([]byte, 1024)
	copy(b[0:], "\x7fELF")
	b[4], b[5], b[6] = 2, 1, 1
	binary.LittleEndian.PutUint16(b[16:], 2) // ET_EXEC
	binary.LittleEndian.PutUint16(b[18:], 62)
	binary.LittleEndian.PutUint32(b[20:], 1)
	binary.LittleEndian.PutUint64(b[24:], 0x400000)
	binary.LittleEndian.PutUint64(b[32:], 64) // e_phoff
	binary.LittleEndian.PutUint16(b[52:], 64)
	binary.LittleEndian.PutUint16(b[54:], 56)
	binary.LittleEndian.PutUint16(b[56:], 1) // e_phnum
	binary.LittleEndian.PutUint16(b[58:], 64)
	ph := b[64:]
	binary.LittleEndian.PutUint32(ph[0:], 1) // PT_LOAD
	binary.LittleEndian.PutUint32(ph[4:], 7) // R W X
	binary.LittleEndian.PutUint64(ph[32:], uint64(len(b)))
	binary.LittleEndian.PutUint64(ph[40:], uint64(len(b)))
	for i := 128; i < len(b); i++ {
		b[i] = byte((i * 37) % 256)
	}
	for i := 128; i < len(b); i += 256 {
		for j := 0; j < 256 && i+j < len(b); j++ {
			b[i+j] = byte(j)
		}
	}
	return b
}

func TestV2PEAndELFStructuralHeuristics(t *testing.T) {
	r := avScanBytes(t, "packed.exe", v2TestPE(), nil)
	if len(r.Files) != 1 || r.Files[0].Analysis == nil || r.Files[0].Analysis.PE == nil {
		t.Fatalf("missing PE analysis: %+v", r.Files)
	}
	p := r.Files[0].Analysis.PE
	if !p.RWX || !p.Packed || p.Sections != 1 || p.Machine != "x86_64" {
		t.Fatalf("unexpected PE analysis: %+v", p)
	}
	if !hasFinding(r, "PE_RWX_SECTION", "packed.exe", "executable writable") || !hasFinding(r, "PE_PACKED_OR_OBFUSCATED", "packed.exe", "packed PE") {
		t.Fatalf("missing v2 PE findings: %+v", r.Findings)
	}
	if r.State != "review" || (r.State == "blocked") {
		t.Fatalf("PE review heuristics must stay non-malware review: state=%s score=%d", r.State, r.Score)
	}
	for _, f := range r.Findings {
		if f.Rule == "PE_RWX_SECTION" && (f.Confidence == "" || len(f.Tags) == 0) {
			t.Fatalf("v2 finding metadata missing: %+v", f)
		}
	}
	re := avScanBytes(t, "packed.elf", v2TestELF(), nil)
	if len(re.Files) != 1 || re.Files[0].Analysis == nil || re.Files[0].Analysis.ELF == nil {
		t.Fatalf("missing ELF analysis: %+v", re.Files)
	}
	e := re.Files[0].Analysis.ELF
	if !e.RWX || !e.Packed || e.Class != "64" || e.Machine != "x86_64" {
		t.Fatalf("unexpected ELF analysis: %+v", e)
	}
	if !hasFinding(re, "ELF_STRUCTURAL_ANOMALY", "packed.elf", "rwx") || re.State != "review" {
		t.Fatalf("missing v2 ELF finding: findings=%+v state=%s", re.Findings, re.State)
	}
}
