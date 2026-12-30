package main

import (
	"encoding/binary"
	"unicode/utf16"
)

func v2TestCFB(src string) []byte {
	const ss = 512
	data := []byte{0x01, 0xFF, 0x3F}
	raw := make([]byte, 4096)
	copy(raw, []byte(src))
	data = append(data, raw...)
	nData := (len(data) + ss - 1) / ss
	b := make([]byte, (3+nData)*ss)
	copy(b[:8], []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1})
	binary.LittleEndian.PutUint16(b[24:], 0x3E)
	binary.LittleEndian.PutUint16(b[26:], 3)
	binary.LittleEndian.PutUint16(b[28:], 0xFFFE)
	binary.LittleEndian.PutUint16(b[30:], 9)
	binary.LittleEndian.PutUint16(b[32:], 6)
	binary.LittleEndian.PutUint32(b[44:], 1)
	binary.LittleEndian.PutUint32(b[48:], 1)
	binary.LittleEndian.PutUint32(b[56:], 4096)
	binary.LittleEndian.PutUint32(b[60:], 0xFFFFFFFE)
	binary.LittleEndian.PutUint32(b[68:], 0xFFFFFFFE)
	for i := 0; i < 109; i++ {
		binary.LittleEndian.PutUint32(b[76+4*i:], 0xFFFFFFFF)
	}
	binary.LittleEndian.PutUint32(b[76:], 0)
	fat := b[ss : 2*ss]
	for i := 0; i < ss/4; i++ {
		binary.LittleEndian.PutUint32(fat[4*i:], 0xFFFFFFFF)
	}
	binary.LittleEndian.PutUint32(fat[0:], 0xFFFFFFFD)
	binary.LittleEndian.PutUint32(fat[4:], 0xFFFFFFFE)
	for i := 0; i < nData; i++ {
		next := uint32(0xFFFFFFFE)
		if i+1 < nData {
			next = uint32(2 + i + 1)
		}
		binary.LittleEndian.PutUint32(fat[4*(2+i):], next)
	}
	dir := b[2*ss : 3*ss]
	putEntry := func(off int, name string, typ byte, start uint32, size uint64) {
		u := utf16.Encode([]rune(name))
		for i, v := range u {
			binary.LittleEndian.PutUint16(dir[off+2*i:], v)
		}
		binary.LittleEndian.PutUint16(dir[off+64:], uint16((len(u)+1)*2))
		dir[off+66] = typ
		binary.LittleEndian.PutUint32(dir[off+116:], start)
		binary.LittleEndian.PutUint64(dir[off+120:], size)
	}
	putEntry(0, "Root Entry", 5, 0xFFFFFFFE, 0)
	putEntry(128, "VBA", 2, 2, uint64(len(data)))
	copy(b[3*ss:], data)
	return b
}
