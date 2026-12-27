package av

import (
	"engine/v2/internal/bytex"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/pefmt"
	"engine/v2/internal/strx"
)

func avPEMachine(m uint16) string {
	switch m {
	case pefmt.IMAGE_FILE_MACHINE_I386:
		return "x86"
	case pefmt.IMAGE_FILE_MACHINE_AMD64:
		return "x86_64"
	case pefmt.IMAGE_FILE_MACHINE_ARM:
		return "arm"
	case pefmt.IMAGE_FILE_MACHINE_ARM64:
		return "arm64"
	}
	return fmtx.Sprintf("0x%04x", m)
}

func avPEPackerSignals(b []byte) []string {
	var out []string
	for _, x := range []struct{ name, sig string }{
		{"upx", "UPX!"}, {"upx0", ".UPX0"}, {"upx1", ".UPX1"},
		{"mpress", "MPRESS1"}, {"aspack", "ASPack"}, {"themida", "Themida"},
		{"vmprotect", "VMProtect"}, {"pecompact", "PECompact"},
	} {
		if bytex.Contains(b, []byte(x.sig)) {
			out = append(out, x.name)
		}
	}
	return out
}

func avAnalyzePEv2(a *avRun, name string, b []byte, an *avFileAnalysis) {
	if a.stopCtx() {
		return
	}
	f, err := pefmt.NewFileBytes(b)
	if err != nil {
		return
	}
	defer f.Close()
	p := &avPEAnalysis{Machine: avPEMachine(f.Machine), Sections: len(f.Sections)}
	if libs, e := f.ImportedLibraries(); e == nil {
		p.Imports = len(libs)
	}
	execSection, rwx := false, false
	entryOutside := false
	var entryRVA uint32
	switch oh := f.OptionalHeader.(type) {
	case *pefmt.OptionalHeader32:
		entryRVA = oh.AddressOfEntryPoint
	case *pefmt.OptionalHeader64:
		entryRVA = oh.AddressOfEntryPoint
	}
	if entryRVA != 0 {
		inside := false
		for _, sec := range f.Sections {
			sz := sec.VirtualSize
			if sz == 0 {
				sz = sec.Size
			}
			if uint64(entryRVA) >= uint64(sec.VirtualAddress) && uint64(entryRVA) < uint64(sec.VirtualAddress)+uint64(sz) {
				inside = true
				break
			}
		}
		if !inside {
			entryOutside = true
			p.Signals = avAddSignal(p.Signals, "entry_outside_sections")
		}
	}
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
	overlayHigh := false
	if p.OverlayBytes >= 4096 && maxEnd > 0 && maxEnd < int64(len(b)) {
		if ent := avShannonEntropy(b[maxEnd:]); ent >= 7.4 {
			overlayHigh = true
			p.Signals = avAddSignal(p.Signals, "overlay_high_entropy")
		}
	}
	if syms, e := f.ImportedSymbols(); e == nil {
		if susp := avV3PESuspiciousImports(syms); len(susp) > 0 {
			p.SuspiciousImports = susp
			p.Signals = avAddSignal(p.Signals, "suspicious_imports")
		}
	}
	if avV3PEOverlappingSections(f) {
		p.Signals = avAddSignal(p.Signals, "overlapping_sections")
	}
	info := avV3PEInspect(f, b)
	if info != nil {
		p.ResourceEntropy = info.ResourceEntropy
		p.TLS = info.TLS
		p.Signed = info.Signed
		p.DotNet = info.DotNet
		p.Anomalies = info.Anomalies
		for _, s := range info.Signals {
			p.Signals = avAddSignal(p.Signals, s)
		}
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
			fmtx.Sprintf("executable writable section (machine=%s sections=%d)", p.Machine, p.Sections),
			"review", 20, avFindingMeta{Confidence: "high", Tags: []string{"v2", "pe", "memory-protection"}})
	}
	if p.Packed {
		a.addWithMeta("medium", "PE_PACKED_OR_OBFUSCATED", name,
			fmtx.Sprintf("packed PE indicators: %s (max_section_entropy=%.2f imports=%d)", strx.Join(p.Signals, ","), p.MaxSectionEntropy, p.Imports),
			"review", 25, avFindingMeta{Confidence: "medium", Tags: []string{"v2", "pe", "packer"}})
	}
	if !p.Signed && (len(p.SuspiciousImports) >= 2 || (len(p.SuspiciousImports) >= 1 && (p.RWX || p.Packed))) {
		a.addWithMeta("medium", "PE_SUSPICIOUS_IMPORTS", name,
			"suspicious PE imports: "+strx.Join(p.SuspiciousImports, ", "),
			"review", 25, avFindingMeta{Confidence: "medium", Tags: []string{"v3", "pe", "imports"}})
	}
	if overlayHigh && !p.Signed {
		a.addWithMeta("medium", "PE_OVERLAY_HIGH_ENTROPY", name,
			fmtx.Sprintf("high-entropy PE overlay (%d bytes)", p.OverlayBytes),
			"review", 20, avFindingMeta{Confidence: "medium", Tags: []string{"v3", "pe", "overlay"}})
	}
	if entryOutside {
		a.addWithMeta("medium", "PE_ENTRY_OUTSIDE_SECTIONS", name,
			fmtx.Sprintf("PE entry point RVA 0x%x is outside all sections", entryRVA),
			"review", 20, avFindingMeta{Confidence: "high", Tags: []string{"v3", "pe", "anti-evasion"}})
	}
	if avV2HasSignal(p.Signals, "overlapping_sections") {
		a.addWithMeta("medium", "PE_OVERLAPPING_SECTIONS", name,
			"PE sections have overlapping raw data ranges",
			"review", 25, avFindingMeta{Confidence: "high", Tags: []string{"v3", "pe", "anti-evasion"}})
	}
	if info != nil {
		if info.ResourceHigh && !info.Signed && (p.RWX || p.Packed) {
			a.addWithMeta("medium", "PE_RESOURCE_HIGH_ENTROPY", name,
				fmtx.Sprintf("PE resource data entropy %.2f", info.ResourceEntropy),
				"review", 20, avFindingMeta{Confidence: "medium", Tags: []string{"v4", "pe", "resource"}})
		}
		if info.TLS && info.TLSCallbacks > 0 {
			a.addWithMeta("medium", "PE_TLS_DIRECTORY", name,
				fmtx.Sprintf("PE TLS directory present (callbacks=%d)", info.TLSCallbacks),
				"review", 15, avFindingMeta{Confidence: "medium", Tags: []string{"v4", "pe", "tls"}})
		}
		if info.CertInvalid {
			a.addWithMeta("medium", "PE_CERTIFICATE_TABLE_INVALID", name,
				"PE certificate table is malformed or out of bounds",
				"review", 20, avFindingMeta{Confidence: "high", Tags: []string{"v4", "pe", "certificate"}})
		}
		if info.SectionOOB {
			a.addWithMeta("medium", "PE_SECTION_OUT_OF_BOUNDS", name,
				"PE section raw data extends beyond end of file",
				"review", 15, avFindingMeta{Confidence: "high", Tags: []string{"v4", "pe", "anti-evasion"}})
		}
		if info.VirtualOnlyExec {
			a.addWithMeta("medium", "PE_VIRTUAL_ONLY_EXEC_SECTION", name,
				"PE has executable section with no raw data (virtual only)",
				"review", 15, avFindingMeta{Confidence: "medium", Tags: []string{"v4", "pe", "anti-evasion"}})
		}
	}
	if an != nil {
		avV3Ensure(an)
	}
}
