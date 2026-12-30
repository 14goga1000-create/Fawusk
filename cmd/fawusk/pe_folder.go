package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func peSafeName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "item"
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			b.WriteByte('_')
		default:
			if r < 32 {
				b.WriteByte('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	out := strings.TrimRight(b.String(), ". ")
	if out == "" {
		return "item"
	}
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

func peUniqueName(used map[string]bool, name string) string {
	lower := strings.ToLower(name)
	if !used[lower] {
		used[lower] = true
		return name
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s_%d", name, i)
		l := strings.ToLower(cand)
		if !used[l] {
			used[l] = true
			return cand
		}
	}
}

func peSummaryLines(p *peInspection) []string {
	var lines []string
	add := func(k string, v any) {
		lines = append(lines, fmt.Sprintf("%-22s %v", k+":", v))
	}
	add("File", filepath.Base(p.Path))
	add("Size", p.FileSize)
	arch := "PE32"
	if p.Is64 {
		arch = "PE32+"
	}
	add("Format", arch)
	add("Machine", fmt.Sprintf("%s (0x%04X)", p.Machine, p.MachineHex))
	add("Subsystem", p.Subsystem)
	add("Linker", p.Linker)
	add("Timestamp", fmt.Sprintf("%d (%s UTC)", p.Timestamp, time.Unix(int64(p.Timestamp), 0).UTC().Format("2006-01-02 15:04:05")))
	add("Characteristics", strings.Join(p.Characteristics, ", "))
	add("DLL characteristics", strings.Join(p.DllChar, ", "))
	add("Image base", fmt.Sprintf("0x%X", p.ImageBase))
	add("Entry RVA", fmt.Sprintf("0x%X", p.EntryRVA))
	add("Entry offset", fmt.Sprintf("0x%X", p.EntryOffset))
	add("Section alignment", fmt.Sprintf("0x%X", p.SectionAlign))
	add("File alignment", fmt.Sprintf("0x%X", p.FileAlign))
	add("Size of image", fmt.Sprintf("0x%X", p.SizeOfImage))
	add("Size of headers", fmt.Sprintf("0x%X", p.SizeOfHeaders))
	add("Checksum", fmt.Sprintf("0x%08X", p.Checksum))
	add("Sections", len(p.Sections))
	add("Data directories", len(p.DataDirs))
	add("Import DLLs", len(p.Imports))
	add("Import functions", p.ImportTotal)
	add("Exports", p.ExportTotal)
	if p.ExportDLL != "" {
		add("Export DLL", p.ExportDLL)
	}
	add("Authenticode signature", p.HasSignature)
	if p.HasSignature {
		add("Signature", fmt.Sprintf("offset 0x%X, size %d", p.SignOffset, p.SignSize))
	}
	clr := "no"
	if p.HasCLR {
		clr = "yes"
		if p.CLRVersion != "" {
			clr += " (runtime " + p.CLRVersion + ")"
		}
	}
	add(".NET / CLR", clr)
	add("Overlay size", p.OverlaySize)
	if len(p.PackerHints) > 0 {
		add("Packer hints", strings.Join(p.PackerHints, ", "))
	}
	if len(p.VersionFields) > 0 {
		add("Version fields", len(p.VersionFields))
	}
	if p.Manifest != "" {
		add("Manifest", "Metadata/Manifest.xml")
	}
	if p.StringTotal > 0 {
		add("Strings", fmt.Sprintf("%d (sample %d in Strings/Strings.txt)", p.StringTotal, len(p.Strings)))
	}
	if p.SampleNote != "" {
		add("Note", p.SampleNote)
	}
	return lines
}

// extractPEFolder turns the PE inspection into a browsable folder tree.
func extractPEFolder(exePath, destRoot string) error {
	p, err := inspectPEFile(exePath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destRoot, 0o755); err != nil {
		return err
	}
	write := func(rel string, data string) error {
		full := filepath.Join(destRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		return os.WriteFile(full, []byte(data), 0o644)
	}

	if err := write("Info/Summary.txt", strings.Join(peSummaryLines(p), "\r\n")+"\r\n"); err != nil {
		return err
	}

	used := map[string]bool{}
	for i, s := range p.Sections {
		name := peUniqueName(used, peSafeName(s.Name))
		if name == "item" || name == "" {
			name = fmt.Sprintf("section_%d", i+1)
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Name: %s\r\n", s.Name)
		fmt.Fprintf(&b, "Virtual address: 0x%X\r\n", s.Virtual)
		fmt.Fprintf(&b, "Virtual size: %d\r\n", s.VirtualLen)
		fmt.Fprintf(&b, "Raw offset: 0x%X\r\n", s.RawOffset)
		fmt.Fprintf(&b, "Raw size: %d\r\n", s.RawSize)
		fmt.Fprintf(&b, "Flags: %s\r\n", s.Flags)
		fmt.Fprintf(&b, "Entropy: %.4f\r\n", s.Entropy)
		if err := write("Sections/"+name+".txt", b.String()); err != nil {
			return err
		}
	}

	used = map[string]bool{}
	for _, imp := range p.Imports {
		name := peUniqueName(used, peSafeName(imp.DLL))
		var b strings.Builder
		fmt.Fprintf(&b, "DLL: %s\r\n", imp.DLL)
		fmt.Fprintf(&b, "Functions: %d (shown %d)\r\n", imp.Total, len(imp.Funcs))
		for _, f := range imp.Funcs {
			b.WriteString(f)
			b.WriteString("\r\n")
		}
		if imp.Total > len(imp.Funcs) {
			fmt.Fprintf(&b, "... %d more\r\n", imp.Total-len(imp.Funcs))
		}
		if err := write("Imports/"+name+".txt", b.String()); err != nil {
			return err
		}
	}

	var exp strings.Builder
	if p.ExportDLL != "" {
		fmt.Fprintf(&exp, "DLL: %s\r\n", p.ExportDLL)
	}
	fmt.Fprintf(&exp, "Exports: %d (shown %d)\r\n", p.ExportTotal, len(p.Exports))
	for _, e := range p.Exports {
		exp.WriteString(e)
		exp.WriteString("\r\n")
	}
	if p.ExportTotal > len(p.Exports) {
		fmt.Fprintf(&exp, "... %d more\r\n", p.ExportTotal-len(p.Exports))
	}
	if err := write("Exports/Exports.txt", exp.String()); err != nil {
		return err
	}

	var dd strings.Builder
	for _, d := range p.DataDirs {
		fmt.Fprintf(&dd, "%2d %-18s RVA 0x%08X  size %d\r\n", d.Index, d.Name, d.RVA, d.Size)
	}
	if err := write("Metadata/DataDirectories.txt", dd.String()); err != nil {
		return err
	}

	var ver strings.Builder
	for _, f := range p.VersionFields {
		fmt.Fprintf(&ver, "%s: %s\r\n", f.Key, f.Value)
	}
	if err := write("Metadata/VersionInfo.txt", ver.String()); err != nil {
		return err
	}
	if p.Manifest != "" {
		if err := write("Metadata/Manifest.xml", p.Manifest); err != nil {
			return err
		}
	}

	var strs strings.Builder
	for _, s := range p.Strings {
		strs.WriteString(s)
		strs.WriteString("\r\n")
	}
	if err := write("Strings/Strings.txt", strs.String()); err != nil {
		return err
	}
	return nil
}
