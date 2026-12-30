package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

func avELFMachine(m uint16) string {
	switch m {
	case 3:
		return "x86"
	case 8:
		return "mips"
	case 20:
		return "ppc"
	case 40:
		return "arm"
	case 62:
		return "x86_64"
	case 183:
		return "aarch64"
	case 243:
		return "riscv"
	}
	return fmt.Sprintf("0x%04x", m)
}

// avAnalyzeELFv2 parses ELF headers/program headers from the bounded sample
// and records structural metadata. A review finding fires only when a
// writable+executable loadable segment or a strong packed indicator is seen.
func avAnalyzeELFv2(a *avRun, name string, b []byte, an *avFileAnalysis) {
	if len(b) < 52 || b[0] != 0x7f || b[1] != 'E' || b[2] != 'L' || b[3] != 'F' {
		return
	}
	class := b[4]
	var bo binary.ByteOrder
	if b[5] == 2 {
		bo = binary.BigEndian
	} else if b[5] == 1 {
		bo = binary.LittleEndian
	} else {
		return
	}
	if class != 1 && class != 2 {
		return
	}
	if class == 2 && len(b) < 64 {
		return
	}
	p := &avELFAnalysis{Class: "32"}
	if class == 2 {
		p.Class = "64"
	}
	p.Machine = avELFMachine(bo.Uint16(b[18:20]))
	var phoff, shoff, maxEnd uint64
	var phentsize, phnum, shentsize, shnum uint16
	if class == 1 {
		phoff = uint64(bo.Uint32(b[28:32]))
		shoff = uint64(bo.Uint32(b[32:36]))
		phentsize, phnum = bo.Uint16(b[42:44]), bo.Uint16(b[44:46])
		shentsize, shnum = bo.Uint16(b[46:48]), bo.Uint16(b[48:50])
	} else {
		phoff = bo.Uint64(b[32:40])
		shoff = bo.Uint64(b[40:48])
		phentsize, phnum = bo.Uint16(b[54:56]), bo.Uint16(b[56:58])
		shentsize, shnum = bo.Uint16(b[58:60]), bo.Uint16(b[60:62])
	}
	maxPH := uint64(phnum)
	if maxPH > 256 {
		maxPH = 256
	}
	minPHEnt := uint64(32)
	if class == 2 {
		minPHEnt = 56
	}
	endWithin := func(off, size uint64) uint64 {
		if off >= uint64(len(b)) {
			return 0
		}
		if size > uint64(len(b))-off {
			return uint64(len(b))
		}
		return off + size
	}
	if phentsize >= uint16(minPHEnt) {
		for i := uint64(0); i < maxPH; i++ {
			if phoff > uint64(len(b)) || i*uint64(phentsize) > uint64(len(b))-phoff {
				break
			}
			off := phoff + i*uint64(phentsize)
			if uint64(phentsize) > uint64(len(b))-off {
				break
			}
			ph := b[off : off+uint64(phentsize)]
			var ptype, pflags uint32
			var poff, pfilesz uint64
			if class == 1 {
				ptype = bo.Uint32(ph[0:4])
				poff, pfilesz = uint64(bo.Uint32(ph[4:8])), uint64(bo.Uint32(ph[16:20]))
				pflags = bo.Uint32(ph[24:28])
			} else {
				ptype = bo.Uint32(ph[0:4])
				pflags = bo.Uint32(ph[4:8])
				poff, pfilesz = bo.Uint64(ph[8:16]), bo.Uint64(ph[32:40])
			}
			if ptype == 1 { // PT_LOAD
				p.Segments++
				if poff < uint64(len(b)) {
					if end := endWithin(poff, pfilesz); end > maxEnd {
						maxEnd = end
					}
				}
				if pflags&1 != 0 && pflags&2 != 0 && pfilesz > 0 {
					p.RWX = true
				}
			}
			if ptype == 3 && poff < uint64(len(b)) && p.Interp == "" { // PT_INTERP
				end := endWithin(poff, pfilesz)
				interp := bytes.TrimRight(b[poff:end], "\x00")
				if len(interp) > 0 && len(interp) <= 256 {
					p.Interp = string(interp)
				}
			}
		}
	}
	if shoff > 0 && shentsize >= 40 && shoff < uint64(len(b)) {
		p.Sections = int(shnum)
		if shend := shoff + uint64(shnum)*uint64(shentsize); shend <= uint64(len(b)) {
			if shend > maxEnd {
				maxEnd = shend
			}
		}
	}
	if maxEnd > 0 && maxEnd < uint64(len(b)) {
		p.OverlayBytes = int(uint64(len(b)) - maxEnd)
	}
	p.Packed = (shnum == 0 && phnum > 0 && len(b) >= 4096) || (an.EntropyBits >= 7.4 && p.RWX)
	if p.Packed {
		p.Signals = append(p.Signals, "packed_or_sectionless")
	}
	if p.RWX {
		p.Signals = append(p.Signals, "rwx_segment")
	}
	an.ELF = p
	if p.RWX || p.Packed {
		a.addWithMeta("medium", "ELF_STRUCTURAL_ANOMALY", name,
			fmt.Sprintf("elf %s machine=%s rwx=%v packed=%v entropy=%.2f", p.Class, p.Machine, p.RWX, p.Packed, an.EntropyBits),
			"review", 25, avFindingMeta{Confidence: "medium", Tags: []string{"v2", "elf", "heuristic"}})
	}
}
