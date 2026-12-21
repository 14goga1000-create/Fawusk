package av

import (
	"bytes"
	"debug/pe"
	"fmt"
	"strings"
)

func avPEMachine(m uint16) string {
	switch m {
	case pe.IMAGE_FILE_MACHINE_I386:
		return "x86"
	case pe.IMAGE_FILE_MACHINE_AMD64:
		return "x86_64"
	case pe.IMAGE_FILE_MACHINE_ARM:
		return "arm"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		return "arm64"
	}
	return fmt.Sprintf("0x%04x", m)
}

func avPEPackerSignals(b []byte) []string {
	var out []string
	for _, x := range []struct{ name, sig string }{
		{"upx", "UPX!"}, {"upx0", ".UPX0"}, {"upx1", ".UPX1"},
		{"mpress", "MPRESS1"}, {"aspack", "ASPack"}, {"themida", "Themida"},
		{"vmprotect", "VMProtect"}, {"pecompact", "PECompact"},
	} {
		if bytes.Contains(b, []byte(x.sig)) {
			out = append(out, x.name)
		}
	}
	return out
}

func avAnalyzePEv2(a *avRun, name string, b []byte, an *avFileAnalysis) {
	if a.stopCtx() {
		return
	}
	f, err := pe.NewFile(bytes.NewReader(b))
	if err != nil {
		return
	}
	defer f.Close()
	p := &avPEAnalysis{Machine: avPEMachine(f.Machine), Sections: len(f.Sections)}
	if libs, e := f.ImportedLibraries(); e == nil {
		p.Imports = len(libs)
	}
	execSection, rwx := false, false
	maxEnd := int64(0)
	for _, sec := range f.Sections {
		off, size := int64(sec.Offset), int64(sec.Size)
		if off > 0 && size > 0 && off+size > maxEnd {
			maxEnd = off + size
		}
		if sec.Characteristics&0x20000000 != 0 {
			execSection = true
			if sec.Characteristics&0x80000000 != 0 && size > 0 {
				rwx = true
			}
		}
		if off >= 0 && size > 0 && off < int64(len(b)) {
			end := off + size
			if end > int64(len(b)) {
				end = int64(len(b))
			}
			if e := avShannonEntropy(b[off:end]); e > p.MaxSectionEntropy {
				p.MaxSectionEntropy = e
			}
		}
	}
	if maxEnd > 0 && maxEnd < int64(len(b)) {
		p.OverlayBytes = int(int64(len(b)) - maxEnd)
	}
	packer := avPEPackerSignals(b[:min(len(b), 4<<20)])
	p.Signals = append(p.Signals, packer...)
	p.RWX = rwx
	p.Packed = len(packer) > 0 || (p.MaxSectionEntropy >= 7.4 && p.Sections > 0 && p.Sections <= 3 && p.Imports <= 2 && execSection)
	if p.Packed {
		p.Signals = avAddSignal(p.Signals, "packed_heuristic")
		an.Packed = true
		an.Signals = avAddSignal(an.Signals, "pe_packed")
	}
	if p.MaxSectionEntropy >= 7.4 && len(p.Signals) == 0 {
		p.Signals = avAddSignal(p.Signals, "high_section_entropy")
	}
	an.PE = p
	if p.RWX {
		a.addWithMeta("medium", "PE_RWX_SECTION", name,
			fmt.Sprintf("executable writable section (machine=%s sections=%d)", p.Machine, p.Sections),
			"review", 20, avFindingMeta{Confidence: "high", Tags: []string{"v2", "pe", "memory-protection"}})
	}
	if p.Packed {
		a.addWithMeta("medium", "PE_PACKED_OR_OBFUSCATED", name,
			fmt.Sprintf("packed PE indicators: %s (max_section_entropy=%.2f imports=%d)", strings.Join(p.Signals, ","), p.MaxSectionEntropy, p.Imports),
			"review", 25, avFindingMeta{Confidence: "medium", Tags: []string{"v2", "pe", "packer"}})
	}
}
