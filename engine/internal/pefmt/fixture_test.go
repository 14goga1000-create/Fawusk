package pefmt

import "encoding/binary"

func testPE() []byte {
	b := make([]byte, 0x800)
	copy(b[0:], "MZ")
	binary.LittleEndian.PutUint32(b[0x3c:], 0x40)
	copy(b[0x40:], "PE\x00\x00")
	coff := 0x44
	binary.LittleEndian.PutUint16(b[coff:], IMAGE_FILE_MACHINE_AMD64)
	binary.LittleEndian.PutUint16(b[coff+2:], 2)
	binary.LittleEndian.PutUint16(b[coff+16:], 0xf0)
	opt := 0x58
	binary.LittleEndian.PutUint16(b[opt:], 0x20b)
	binary.LittleEndian.PutUint32(b[opt+16:], 0x1000)
	binary.LittleEndian.PutUint32(b[opt+108:], 16)
	binary.LittleEndian.PutUint32(b[opt+112+8:], 0x2000)
	binary.LittleEndian.PutUint32(b[opt+112+12:], 0x100)
	sec := 0x148
	addSec := func(off int, name string, va, vs, raw, ptr uint32) {
		copy(b[off:off+8], name)
		binary.LittleEndian.PutUint32(b[off+8:], vs)
		binary.LittleEndian.PutUint32(b[off+12:], va)
		binary.LittleEndian.PutUint32(b[off+16:], raw)
		binary.LittleEndian.PutUint32(b[off+20:], ptr)
	}
	addSec(sec, ".text", 0x1000, 0x200, 0x200, 0x400)
	addSec(sec+40, ".idata", 0x2000, 0x200, 0x200, 0x600)
	binary.LittleEndian.PutUint32(b[0x600:], 0x2040)
	binary.LittleEndian.PutUint32(b[0x600+12:], 0x2080)
	binary.LittleEndian.PutUint32(b[0x600+16:], 0x2060)
	binary.LittleEndian.PutUint64(b[0x640:], 0x20a0)
	binary.LittleEndian.PutUint64(b[0x648:], 0x20b0)
	copy(b[0x680:], "kernel32.dll\x00")
	copy(b[0x6a0+2:], "CreateFileW\x00")
	copy(b[0x6b0+2:], "URLDownloadToFileW\x00")
	return b
}
