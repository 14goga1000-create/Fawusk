package av

import (
	"engine/v2/internal/bytex"
	"engine/v2/internal/encode"
	"engine/v2/internal/fmtx"
)

type avELFOrder struct{ big bool }

func (o avELFOrder) u16(b []byte) uint16 {
	if o.big {
		return encode.Uint16BE(b)
	}
	return encode.Uint16LE(b)
}

func (o avELFOrder) u32(b []byte) uint32 {
	if o.big {
		return encode.Uint32BE(b)
	}
	return encode.Uint32LE(b)
}

func (o avELFOrder) u64(b []byte) uint64 {
	if o.big {
		return encode.Uint64BE(b)
	}
	return encode.Uint64LE(b)
}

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
	return fmtx.Sprintf("0x%04x", m)
}

// avAnalyzeELFv2 parses ELF headers/program headers from the bounded sample
// and records structural metadata. A review finding fires only when a
// writable+executable loadable segment or a strong packed indicator is seen.
func avAnalyzeELFv2(a *avRun, name string, b []byte, an *avFileAnalysis) {
	if a.stopCtx() {
		return
	}
	if len(b) < 52 || b[0] != 0x7f || b[1] != 'E' || b[2] != 'L' || b[3] != 'F' {
		return
	}
	class := b[4]
	var bo avELFOrder
	if b[5] == 2 {
		bo.big = true
	} else if b[5] == 1 {
		bo.big = false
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
	p.Machine = avELFMachine(bo.u16(b[18:20]))
	var phoff, shoff, maxEnd uint64
	var phentsize, phnum, shentsize, shnum uint16
	if class == 1 {
		phoff = uint64(bo.u32(b[28:32]))
		shoff = uint64(bo.u32(b[32:36]))
		phentsize, phnum = bo.u16(b[42:44]), bo.u16(b[44:46])
		shentsize, shnum = bo.u16(b[46:48]), bo.u16(b[48:50])
	} else {
		phoff = bo.u64(b[32:40])
		shoff = bo.u64(b[40:48])
		phentsize, phnum = bo.u16(b[54:56]), bo.u16(b[56:58])
		shentsize, shnum = bo.u16(b[58:60]), bo.u16(b[60:62])
	}
	maxPH := uint64(phnum)
	if maxPH > 256 {
		maxPH = 256
	}
	minPHEnt := uint64(32)
	if class == 2 {
		minPHEnt = 56
	}
	execStack := false
	if phentsize >= uint16(minPHEnt) && phoff <= uint64(len(b)) {
		entSize := uint64(phentsize)
		remaining := uint64(len(b)) - phoff
		for i := uint64(0); i < maxPH; i++ {
			if i > remaining/entSize {
				break
			}
			off := phoff + i*entSize
			if uint64(len(b))-off < entSize {
				break
			}
			ph := b[off : off+entSize]
			var ptype, pflags uint32
			var poff, pfilesz uint64
			if class == 1 {
				ptype = bo.u32(ph[0:4])
				poff, pfilesz = uint64(bo.u32(ph[4:8])), uint64(bo.u32(ph[16:20]))
				pflags = bo.u32(ph[24:28])
			} else {
				ptype = bo.u32(ph[0:4])
				pflags = bo.u32(ph[4:8])
				poff, pfilesz = bo.u64(ph[8:16]), bo.u64(ph[32:40])
			}
			if ptype == 0x6474e551 && pflags&1 != 0 { // GNU_STACK executable
				execStack = true
			}
			if ptype == 1 { // PT_LOAD
				p.Segments++
				if poff < uint64(len(b)) {
					span := pfilesz
					if span > uint64(len(b))-poff {
						span = uint64(len(b)) - poff
					}
					if end := poff + span; end > maxEnd {
						maxEnd = end
					}
				}
				if pflags&1 != 0 && pflags&2 != 0 && pfilesz > 0 {
					p.RWX = true
				}
			}
			if ptype == 3 && poff < uint64(len(b)) && p.Interp == "" { // PT_INTERP
				span := pfilesz
				if span > uint64(len(b))-poff {
					span = uint64(len(b)) - poff
				}
				interp := bytex.TrimRight(b[poff:poff+span], "\x00")
				if len(interp) > 0 && len(interp) <= 256 {
					p.Interp = string(interp)
				}
			}
		}
	}
	if shoff > 0 && shentsize >= 40 && shoff < uint64(len(b)) {
		p.Sections = int(shnum)
		if uint64(shnum) <= (uint64(len(b))-shoff)/uint64(shentsize) {
			if shend := shoff + uint64(shnum)*uint64(shentsize); shend > maxEnd {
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
	if shnum == 0 && phnum > 0 {
		p.Signals = append(p.Signals, "no_section_headers")
	}
	an.ELF = p
	if execStack {
		p.Signals = append(p.Signals, "exec_stack")
	}
	if shnum == 0 && phnum > 0 {
		a.addWithMeta("medium", "ELF_NO_SECTION_HEADERS", name,
			"ELF has program headers but no section headers (stripped/anti-analysis)",
			"review", 15, avFindingMeta{Confidence: "medium", Tags: []string{"v3", "elf", "anti-evasion"}})
	}
	if execStack {
		a.addWithMeta("medium", "ELF_EXEC_STACK", name,
			"ELF GNU_STACK segment is executable",
			"review", 15, avFindingMeta{Confidence: "medium", Tags: []string{"v4", "elf", "memory-protection"}})
	}
	if p.RWX || p.Packed {
		a.addWithMeta("medium", "ELF_STRUCTURAL_ANOMALY", name,
			fmtx.Sprintf("elf %s machine=%s rwx=%v packed=%v entropy=%.2f", p.Class, p.Machine, p.RWX, p.Packed, an.EntropyBits),
			"review", 25, avFindingMeta{Confidence: "medium", Tags: []string{"v2", "elf", "heuristic"}})
	}
}
