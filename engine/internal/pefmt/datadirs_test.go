package pefmt

import (
	"encoding/binary"
	"testing"
)

func TestDataDirsParsed(t *testing.T) {
	b := testPE()
	opt := 0x58
	dirOff := opt + 112
	binary.LittleEndian.PutUint32(b[dirOff+2*8:], 0x3000)
	binary.LittleEndian.PutUint32(b[dirOff+2*8+4:], 0x80)
	binary.LittleEndian.PutUint32(b[dirOff+4*8:], 0x800)
	binary.LittleEndian.PutUint32(b[dirOff+4*8+4:], 0x40)
	binary.LittleEndian.PutUint32(b[dirOff+10*8:], 0x4000)
	binary.LittleEndian.PutUint32(b[dirOff+10*8+4:], 0x20)
	f, err := NewFileBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.DataDirs) != 16 {
		t.Fatalf("dirs=%d", len(f.DataDirs))
	}
	if f.DataDirs[1].RVA != 0x2000 || f.DataDirs[1].Size != 0x100 {
		t.Fatalf("import dir=%+v", f.DataDirs[1])
	}
	if f.DataDirs[2].RVA != 0x3000 || f.DataDirs[2].Size != 0x80 {
		t.Fatalf("resource dir=%+v", f.DataDirs[2])
	}
	if f.DataDirs[4].RVA != 0x800 || f.DataDirs[4].Size != 0x40 {
		t.Fatalf("security dir=%+v", f.DataDirs[4])
	}
	if f.DataDirs[10].RVA != 0x4000 || f.DataDirs[10].Size != 0x20 {
		t.Fatalf("tls dir=%+v", f.DataDirs[10])
	}
}
