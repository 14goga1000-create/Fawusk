package main

import (
	"bytes"
	"encoding/binary"
)

var avV2OLEMagic = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

type avV2CFBEntry struct {
	name  uint16 // unused placeholder to keep struct simple
	typ   byte
	start uint32
	size  uint64
}

type avV2CFB struct {
	data     []byte
	sector   int
	mini     int
	cutoff   uint32
	fat      []uint32
	miniFat  []uint32
	miniData []byte
	entries  []avV2CFBEntry
}

func avV2CFBOpen(data []byte) (*avV2CFB, bool) {
	if len(data) < 512 || !bytes.Equal(data[:8], avV2OLEMagic) {
		return nil, false
	}
	shift := binary.LittleEndian.Uint16(data[30:])
	miniShift := binary.LittleEndian.Uint16(data[32:])
	if shift < 7 || shift > 16 || miniShift < 3 || miniShift > shift {
		return nil, false
	}
	ss := 1 << int(shift)
	ms := 1 << int(miniShift)
	numFAT := binary.LittleEndian.Uint32(data[44:])
	dirStart := binary.LittleEndian.Uint32(data[48:])
	cutoff := binary.LittleEndian.Uint32(data[56:])
	miniStart := binary.LittleEndian.Uint32(data[60:])
	numMini := binary.LittleEndian.Uint32(data[64:])
	difatStart := binary.LittleEndian.Uint32(data[68:])
	numDIFAT := binary.LittleEndian.Uint32(data[72:])
	if numFAT == 0 || numFAT > 65536 || numMini > 65536 || numDIFAT > 1024 {
		return nil, false
	}
	c := &avV2CFB{data: data, sector: ss, mini: ms, cutoff: cutoff}
	var fatSectors []uint32
	for i := 0; i < 109 && uint32(len(fatSectors)) < numFAT; i++ {
		id := binary.LittleEndian.Uint32(data[76+i*4:])
		if id < 0xFFFFFFFA {
			fatSectors = append(fatSectors, id)
		}
	}
	sid := difatStart
	for steps := uint32(0); uint32(len(fatSectors)) < numFAT && sid < 0xFFFFFFFA && steps < numDIFAT+1; steps++ {
		sec, ok := c.rawSector(sid)
		if !ok {
			return nil, false
		}
		per := ss/4 - 1
		for i := 0; i < per && uint32(len(fatSectors)) < numFAT; i++ {
			id := binary.LittleEndian.Uint32(sec[i*4:])
			if id < 0xFFFFFFFA {
				fatSectors = append(fatSectors, id)
			}
		}
		sid = binary.LittleEndian.Uint32(sec[per*4:])
	}
	if uint32(len(fatSectors)) < numFAT {
		return nil, false
	}
	for i := 0; i < int(numFAT); i++ {
		sec, ok := c.rawSector(fatSectors[i])
		if !ok {
			return nil, false
		}
		for j := 0; j < ss/4; j++ {
			c.fat = append(c.fat, binary.LittleEndian.Uint32(sec[j*4:]))
		}
	}
	if ss == 512 && cutoff > 0x10000 {
		cutoff = 4096
	}
	c.cutoff = cutoff
	dirBytes, ok := c.readChain(dirStart, 1<<24)
	if !ok || len(dirBytes) < 128 {
		return nil, false
	}
	var root avV2CFBEntry
	haveRoot := false
	for off := 0; off+128 <= len(dirBytes); off += 128 {
		typ := dirBytes[off+66]
		if typ != 1 && typ != 2 && typ != 5 {
			continue
		}
		st := binary.LittleEndian.Uint32(dirBytes[off+116:])
		sz := binary.LittleEndian.Uint64(dirBytes[off+120:])
		if ss == 512 {
			sz &= 0xFFFFFFFF
		}
		e := avV2CFBEntry{typ: typ, start: st, size: sz}
		if typ == 5 && !haveRoot {
			root = e
			haveRoot = true
		}
		c.entries = append(c.entries, e)
	}
	if !haveRoot {
		return nil, false
	}
	if root.size > 0 && root.start < 0xFFFFFFFA {
		if rootBytes, ok := c.readChain(root.start, root.size); ok {
			c.miniData = rootBytes
		}
	}
	if miniStart < 0xFFFFFFFA && numMini > 0 && numMini <= 1024 && len(c.miniData) > 0 {
		if mfBytes, ok := c.readChain(miniStart, uint64(numMini)*uint64(ss)); ok {
			for i := 0; i+4 <= len(mfBytes); i += 4 {
				c.miniFat = append(c.miniFat, binary.LittleEndian.Uint32(mfBytes[i:]))
			}
		}
	}
	return c, true
}

func (c *avV2CFB) rawSector(id uint32) ([]byte, bool) {
	off := (uint64(id) + 1) * uint64(c.sector)
	if off > uint64(len(c.data)) || uint64(len(c.data))-off < uint64(c.sector) {
		return nil, false
	}
	return c.data[off : off+uint64(c.sector)], true
}

func (c *avV2CFB) readChain(start uint32, maxBytes uint64) ([]byte, bool) {
	if start >= 0xFFFFFFFA {
		return nil, false
	}
	if maxBytes == 0 || maxBytes > uint64(len(c.data)) {
		maxBytes = uint64(len(c.data))
	}
	maxSectors := int(maxBytes/uint64(c.sector)) + 2
	out := make([]byte, 0, 512)
	sid := start
	for steps := 0; sid < 0xFFFFFFFA && steps < maxSectors; steps++ {
		sec, ok := c.rawSector(sid)
		if !ok {
			return nil, false
		}
		out = append(out, sec...)
		if uint64(len(out)) >= maxBytes {
			break
		}
		if int(sid) >= len(c.fat) {
			return nil, false
		}
		sid = c.fat[sid]
	}
	if maxBytes > 0 && uint64(len(out)) > maxBytes {
		out = out[:maxBytes]
	}
	return out, true
}

func (c *avV2CFB) readStream(e avV2CFBEntry) ([]byte, bool) {
	if e.size > 8<<20 {
		return nil, false
	}
	if e.size == 0 {
		return []byte{}, true
	}
	if e.size < uint64(c.cutoff) && len(c.miniFat) > 0 && len(c.miniData) > 0 {
		out := make([]byte, 0, int(e.size)+c.mini)
		sid := e.start
		maxSteps := len(c.miniFat) + 2
		for steps := 0; sid < 0xFFFFFFFA && uint64(len(out)) < e.size && steps <= maxSteps; steps++ {
			off := uint64(sid) * uint64(c.mini)
			if off > uint64(len(c.miniData)) || uint64(c.mini) > uint64(len(c.miniData))-off || int(sid) >= len(c.miniFat) {
				return nil, false
			}
			out = append(out, c.miniData[int(off):int(off)+c.mini]...)
			sid = c.miniFat[sid]
		}
		if uint64(len(out)) < e.size {
			return nil, false
		}
		return out[:e.size], true
	}
	return c.readChain(e.start, e.size)
}
