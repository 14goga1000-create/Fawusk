package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

type peSectionInfo struct {
	Name       string
	Virtual    uint32
	VirtualLen uint32
	RawOffset  uint32
	RawSize    uint32
	Flags      string
	Entropy    float64
}

type peDataDirInfo struct {
	Index int
	Name  string
	RVA   uint32
	Size  uint32
}

type peImportGroup struct {
	DLL   string
	Funcs []string
	Total int
}

type peVersionField struct {
	Key   string
	Value string
}

type peInspection struct {
	Path            string
	FileSize        int64
	Is64            bool
	Machine         string
	MachineHex      uint16
	Subsystem       string
	Characteristics []string
	Timestamp       uint32
	Linker          string
	EntryRVA        uint32
	EntryOffset     int64
	EntryHex        string
	ImageBase       uint64
	SectionAlign    uint32
	FileAlign       uint32
	SizeOfImage     uint32
	SizeOfHeaders   uint32
	Checksum        uint32
	DllChar         []string
	Sections        []peSectionInfo
	DataDirs        []peDataDirInfo
	Imports         []peImportGroup
	ImportTotal     int
	ExportDLL       string
	Exports         []string
	ExportTotal     int
	HasSignature    bool
	SignOffset      uint32
	SignSize        uint32
	HasCLR          bool
	CLRVersion      string
	VersionFields   []peVersionField
	Manifest        string
	PackerHints     []string
	OverlaySize     int64
	Strings         []string
	StringTotal     int
	SampleNote      string
}

func peMachineName(m uint16) string {
	switch m {
	case 0x014c:
		return "x86 (I386)"
	case 0x8664:
		return "x64 (AMD64)"
	case 0x01c0:
		return "ARM"
	case 0x01c4:
		return "ARMNT"
	case 0xaa64:
		return "ARM64"
	case 0x0200:
		return "IA64"
	case 0x5032:
		return "RISC-V 32"
	case 0x5064:
		return "RISC-V 64"
	case 0x6232:
		return "LoongArch 32"
	case 0x6264:
		return "LoongArch 64"
	}
	return fmt.Sprintf("Unknown (0x%04x)", m)
}

func peSubsystemName(s uint16) string {
	switch s {
	case 0:
		return "Unknown"
	case 1:
		return "Native"
	case 2:
		return "Windows GUI"
	case 3:
		return "Windows console (CUI)"
	case 5:
		return "OS/2 console"
	case 7:
		return "POSIX console"
	case 9:
		return "Windows CE GUI"
	case 10:
		return "EFI application"
	case 11:
		return "EFI boot service driver"
	case 12:
		return "EFI runtime driver"
	case 13:
		return "EFI ROM"
	case 14:
		return "Xbox"
	case 16:
		return "Windows boot application"
	}
	return fmt.Sprintf("Unknown (%d)", s)
}

func peFlagsLabel(value uint32, bits []struct {
	bit  uint32
	name string
}) []string {
	out := make([]string, 0, 5)
	for _, b := range bits {
		if value&b.bit != 0 {
			out = append(out, b.name)
		}
	}
	return out
}

var peFileCharBits = []struct {
	bit  uint32
	name string
}{
	{0x0001, "RELOCS_STRIPPED"},
	{0x0002, "EXECUTABLE_IMAGE"},
	{0x0004, "LINE_NUMS_STRIPPED"},
	{0x0008, "LOCAL_SYMS_STRIPPED"},
	{0x0020, "LARGE_ADDRESS_AWARE"},
	{0x0100, "32BIT_MACHINE"},
	{0x0200, "DEBUG_STRIPPED"},
	{0x1000, "SYSTEM"},
	{0x2000, "DLL"},
	{0x4000, "UP_SYSTEM_ONLY"},
}

var peDllCharBits = []struct {
	bit  uint32
	name string
}{
	{0x0020, "HIGH_ENTROPY_VA"},
	{0x0040, "DYNAMIC_BASE (ASLR)"},
	{0x0080, "FORCE_INTEGRITY"},
	{0x0100, "NX_COMPAT (DEP)"},
	{0x0200, "NO_ISOLATION"},
	{0x0400, "NO_SEH"},
	{0x0800, "NO_BIND"},
	{0x1000, "APPCONTAINER"},
	{0x2000, "WDM_DRIVER"},
	{0x4000, "GUARD_CF"},
	{0x8000, "TERMINAL_SERVER_AWARE"},
}

var peDataDirNames = []string{
	"Export", "Import", "Resource", "Exception", "Certificate", "BaseReloc",
	"Debug", "Architecture", "GlobalPtr", "TLS", "LoadConfig", "BoundImport",
	"IAT", "DelayImport", "CLR Runtime", "Reserved",
}

func peSectionFlags(v uint32) string {
	var b strings.Builder
	if v&0x40000000 != 0 {
		b.WriteByte('R')
	} else {
		b.WriteByte('-')
	}
	if v&0x80000000 != 0 {
		b.WriteByte('W')
	} else {
		b.WriteByte('-')
	}
	if v&0x20000000 != 0 {
		b.WriteByte('X')
	} else {
		b.WriteByte('-')
	}
	if v&0x00000020 != 0 {
		b.WriteString(" CODE")
	}
	if v&0x00000040 != 0 {
		b.WriteString(" DATA")
	}
	if v&0x00000080 != 0 {
		b.WriteString(" BSS")
	}
	return b.String()
}

func peEntropy(data []byte) float64 {
	if len(data) == 0 {
		return 0
	}
	var counts [256]int
	for _, b := range data {
		counts[b]++
	}
	n := float64(len(data))
	var h float64
	for _, c := range counts {
		if c == 0 {
			continue
		}
		p := float64(c) / n
		h -= p * math.Log2(p)
	}
	return h
}

func peSectionEntropy(r *os.File, off, size int64) float64 {
	if off <= 0 || size <= 0 {
		return 0
	}
	if size > 1<<20 {
		size = 1 << 20
	}
	buf := make([]byte, size)
	n, _ := r.ReadAt(buf, off)
	return peEntropy(buf[:n])
}

func peOptional(f *pe.File) (is64 bool, entry uint32, imageBase uint64, secAlign, fileAlign, sizeImage, sizeHeaders, checksum uint32, subsystem uint16, dllChar uint16, dirs []pe.DataDirectory, linker string) {
	switch oh := f.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		return true, oh.AddressOfEntryPoint, oh.ImageBase, oh.SectionAlignment, oh.FileAlignment,
			oh.SizeOfImage, oh.SizeOfHeaders, oh.CheckSum, oh.Subsystem, oh.DllCharacteristics,
			oh.DataDirectory[:], fmt.Sprintf("%d.%d", oh.MajorLinkerVersion, oh.MinorLinkerVersion)
	case *pe.OptionalHeader32:
		return false, oh.AddressOfEntryPoint, uint64(oh.ImageBase), oh.SectionAlignment, oh.FileAlignment,
			oh.SizeOfImage, oh.SizeOfHeaders, oh.CheckSum, oh.Subsystem, oh.DllCharacteristics,
			oh.DataDirectory[:], fmt.Sprintf("%d.%d", oh.MajorLinkerVersion, oh.MinorLinkerVersion)
	}
	return false, 0, 0, 0, 0, 0, 0, 0, 0, 0, nil, ""
}

func peRVAOffset(f *pe.File, rva uint32, fileSize int64) (int64, bool) {
	if rva == 0 {
		return 0, false
	}
	for _, s := range f.Sections {
		va := s.VirtualAddress
		vs := s.VirtualSize
		if vs < s.Size {
			vs = s.Size
		}
		if rva >= va && uint64(rva-va) < uint64(vs) {
			d := uint64(rva - va)
			if d >= uint64(s.Size) {
				return 0, false
			}
			off := int64(uint64(s.Offset) + d)
			if off >= 0 && off < fileSize {
				return off, true
			}
		}
	}
	return 0, false
}

func peReadCString(r *os.File, off int64, max int) string {
	if off < 0 || max <= 0 {
		return ""
	}
	buf := make([]byte, max)
	n, _ := r.ReadAt(buf, off)
	buf = buf[:n]
	if i := bytes.IndexByte(buf, 0); i >= 0 {
		buf = buf[:i]
	}
	b := make([]byte, 0, len(buf))
	for _, c := range buf {
		if c < 0x20 || c == 0x7f {
			break
		}
		b = append(b, c)
	}
	return strings.TrimSpace(string(b))
}

func peParseExports(r *os.File, f *pe.File, dd pe.DataDirectory, fileSize int64) (string, []string, int) {
	if dd.VirtualAddress == 0 || dd.Size == 0 {
		return "", nil, 0
	}
	off, ok := peRVAOffset(f, dd.VirtualAddress, fileSize)
	if !ok {
		return "", nil, 0
	}
	dir := make([]byte, 40)
	if _, e := r.ReadAt(dir, off); e != nil {
		return "", nil, 0
	}
	nameRVA := binary.LittleEndian.Uint32(dir[12:16])
	numFuncs := binary.LittleEndian.Uint32(dir[20:24])
	numNames := binary.LittleEndian.Uint32(dir[24:28])
	addrNames := binary.LittleEndian.Uint32(dir[32:36])
	dllName := ""
	if noff, ok := peRVAOffset(f, nameRVA, fileSize); ok {
		dllName = peReadCString(r, noff, 300)
	}
	total := int(numNames)
	if total == 0 {
		total = int(numFuncs)
	}
	if total > 1000000 {
		total = 0
	}
	shown := int(numNames)
	if shown > 400 {
		shown = 400
	}
	names := make([]string, 0, shown)
	if noff, ok := peRVAOffset(f, addrNames, fileSize); ok && shown > 0 {
		arr := make([]byte, shown*4)
		if _, e := r.ReadAt(arr, noff); e == nil {
			for i := 0; i < shown; i++ {
				nrva := binary.LittleEndian.Uint32(arr[i*4 : i*4+4])
				if sOff, ok := peRVAOffset(f, nrva, fileSize); ok {
					if n := peReadCString(r, sOff, 400); n != "" {
						names = append(names, n)
					}
				}
			}
		}
	}
	return dllName, names, total
}

func peParseImports(f *pe.File) ([]peImportGroup, int) {
	syms, err := f.ImportedSymbols()
	if err != nil || len(syms) == 0 {
		return nil, 0
	}
	groups := make(map[string]*peImportGroup)
	total := 0
	for _, s := range syms {
		lib := "?"
		fn := s
		if i := strings.Index(s, ":"); i >= 0 {
			lib = s[:i]
			fn = s[i+1:]
		}
		lib = strings.TrimSpace(lib)
		if lib == "" {
			lib = "?"
		}
		key := strings.ToLower(lib)
		g := groups[key]
		if g == nil {
			g = &peImportGroup{DLL: lib}
			groups[key] = g
		}
		g.Total++
		total++
		if len(g.Funcs) < 160 {
			g.Funcs = append(g.Funcs, fn)
		}
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]peImportGroup, 0, len(keys))
	for _, k := range keys {
		g := groups[k]
		sort.Strings(g.Funcs)
		out = append(out, *g)
	}
	return out, total
}

func peUTF16Value(data []byte, key string) string {
	pat := make([]byte, 0, len(key)*2+2)
	for _, r := range key {
		pat = append(pat, byte(r), 0)
	}
	pat = append(pat, 0, 0)
	idx := bytes.Index(data, pat)
	if idx < 0 {
		return ""
	}
	pos := idx + len(pat)
	limit := pos + 2*260
	if limit > len(data) {
		limit = len(data)
	}
	for k := 0; k < 4 && pos+1 < limit; k++ {
		if data[pos] != 0 || data[pos+1] != 0 {
			break
		}
		pos += 2
	}
	if (pos-idx)%2 != 0 {
		pos++
	}
	start := pos
	var sb strings.Builder
	for pos+1 < limit {
		v := binary.LittleEndian.Uint16(data[pos : pos+2])
		if v == 0 {
			break
		}
		r := rune(v)
		if !unicode.IsPrint(r) && r != '\t' {
			break
		}
		sb.WriteRune(r)
		pos += 2
	}
	if pos == start {
		return ""
	}
	return strings.TrimSpace(sb.String())
}

func peExtractStrings(data []byte) ([]string, int) {
	seen := make(map[string]bool)
	out := make([]string, 0, 200)
	total := 0
	add := func(kind string, off int, s string) {
		s = strings.TrimSpace(s)
		if len(s) < 4 || len(s) > 220 {
			return
		}
		hasText := false
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				hasText = true
				break
			}
		}
		if !hasText {
			return
		}
		if seen[s] {
			return
		}
		seen[s] = true
		total++
		if len(out) < 300 {
			out = append(out, fmt.Sprintf("%s 0x%06x  %s", kind, off, s))
		}
	}
	// ASCII strings.
	for i := 0; i < len(data); {
		if data[i] >= 0x20 && data[i] < 0x7f {
			j := i + 1
			for j < len(data) && data[j] >= 0x20 && data[j] < 0x7f {
				j++
			}
			if j-i >= 4 {
				add("A", i, string(data[i:j]))
			}
			i = j
			continue
		}
		i++
	}
	// UTF-16 LE strings (Cyrillic version info, manifest, resources).
	for i := 0; i+1 < len(data); {
		v := binary.LittleEndian.Uint16(data[i : i+2])
		r := rune(v)
		if r >= 0x20 && unicode.IsPrint(r) {
			j := i + 2
			units := []uint16{v}
			for j+1 < len(data) && len(units) < 140 {
				v2 := binary.LittleEndian.Uint16(data[j : j+2])
				r2 := rune(v2)
				if r2 < 0x20 || !unicode.IsPrint(r2) {
					break
				}
				units = append(units, v2)
				j += 2
			}
			if len(units) >= 4 {
				add("W", i, string(utf16.Decode(units)))
			}
			i = j
			continue
		}
		i += 2
	}
	return out, total
}

func peFindHints(data []byte, sections []peSectionInfo) []string {
	markers := []struct {
		needle string
		name   string
	}{
		{"UPX!", "UPX"}, {"UPX0", "UPX"}, {"UPX1", "UPX"},
		{".aspack", "ASPack"}, {"ASPack", "ASPack"},
		{"MPRESS", "MPRESS"}, {".themida", "Themida"}, {".vmp0", "VMProtect"},
		{".vmp1", "VMProtect"}, {"PECompact", "PECompact"}, {"NsPack", "NsPack"},
		{"Enigma", "Enigma"}, {"FSG!", "FSG"}, {"MEW", "MEW"},
	}
	found := map[string]bool{}
	for _, m := range markers {
		if bytes.Contains(data, []byte(m.needle)) {
			found[m.name] = true
		}
	}
	for _, s := range sections {
		u := strings.ToUpper(s.Name)
		for _, n := range []string{"UPX", "ASPR", "MPRESS", "VMP", "THEMIDA", "PEC2", "NSP"} {
			if strings.Contains(u, n) {
				found[n] = true
			}
		}
		if s.Entropy >= 7.2 && s.RawSize >= 4096 {
			found["high entropy sections"] = true
		}
	}
	out := make([]string, 0, len(found))
	for k := range found {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func peCLRInfo(r *os.File, f *pe.File, dd pe.DataDirectory, fileSize int64) (bool, string) {
	if dd.VirtualAddress == 0 || dd.Size == 0 {
		return false, ""
	}
	off, ok := peRVAOffset(f, dd.VirtualAddress, fileSize)
	if !ok {
		return true, ""
	}
	hdr := make([]byte, 72)
	if _, e := r.ReadAt(hdr, off); e != nil {
		return true, ""
	}
	metaRVA := binary.LittleEndian.Uint32(hdr[8:12])
	metaOff, ok := peRVAOffset(f, metaRVA, fileSize)
	if !ok {
		return true, ""
	}
	root := make([]byte, 256)
	n, _ := r.ReadAt(root, metaOff)
	root = root[:n]
	if len(root) < 16 || binary.LittleEndian.Uint32(root[0:4]) != 0x424a5342 {
		return true, ""
	}
	vlen := int(binary.LittleEndian.Uint32(root[12:16]))
	if vlen < 0 || vlen > 200 || 16+vlen > len(root) {
		vlen = len(root) - 16
	}
	ver := strings.TrimRight(string(root[16:16+vlen]), "\x00")
	return true, strings.TrimSpace(ver)
}

func inspectPEFile(path string) (*peInspection, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if st.Size() < 64 {
		return nil, errors.New("file is too small to be a PE executable")
	}
	magic := make([]byte, 64)
	if _, e := fh.ReadAt(magic, 0); e != nil {
		return nil, e
	}
	if magic[0] != 'M' || magic[1] != 'Z' {
		return nil, errors.New("not a PE file (missing MZ signature)")
	}
	pf, err := pe.NewFile(fh)
	if err != nil {
		return nil, fmt.Errorf("invalid PE file: %w", err)
	}
	defer pf.Close()
	info := &peInspection{Path: path, FileSize: st.Size(), MachineHex: pf.Machine}
	info.Machine = peMachineName(pf.Machine)
	info.Timestamp = pf.TimeDateStamp
	info.Characteristics = peFlagsLabel(uint32(pf.Characteristics), peFileCharBits)
	var subsystem uint16
	var dllChar uint16
	var dirs []pe.DataDirectory
	is64, entry, imageBase, secAlign, fileAlign, sizeImage, sizeHeaders, checksum, subsystem, dllChar, dirs, linker := peOptional(pf)
	info.Is64 = is64
	info.EntryRVA = entry
	info.ImageBase = imageBase
	info.SectionAlign = secAlign
	info.FileAlign = fileAlign
	info.SizeOfImage = sizeImage
	info.SizeOfHeaders = sizeHeaders
	info.Checksum = checksum
	info.Subsystem = peSubsystemName(subsystem)
	info.DllChar = peFlagsLabel(uint32(dllChar), peDllCharBits)
	info.Linker = linker
	lastRawEnd := int64(0)
	if sizeHeaders > 0 && int64(sizeHeaders) <= st.Size() {
		lastRawEnd = int64(sizeHeaders)
	}
	for _, s := range pf.Sections {
		si := peSectionInfo{
			Name:       s.Name,
			Virtual:    s.VirtualAddress,
			VirtualLen: s.VirtualSize,
			RawOffset:  s.Offset,
			RawSize:    s.Size,
			Flags:      peSectionFlags(s.Characteristics),
			Entropy:    peSectionEntropy(fh, int64(s.Offset), int64(s.Size)),
		}
		info.Sections = append(info.Sections, si)
		end := int64(s.Offset) + int64(s.Size)
		if end > lastRawEnd {
			lastRawEnd = end
		}
	}
	for i, dd := range dirs {
		if dd.VirtualAddress == 0 && dd.Size == 0 {
			continue
		}
		name := fmt.Sprintf("Dir%d", i)
		if i < len(peDataDirNames) {
			name = peDataDirNames[i]
		}
		info.DataDirs = append(info.DataDirs, peDataDirInfo{Index: i, Name: name, RVA: dd.VirtualAddress, Size: dd.Size})
	}
	if len(dirs) > 1 && dirs[1].VirtualAddress != 0 {
		info.Imports, info.ImportTotal = peParseImports(pf)
	}
	if len(dirs) > 0 {
		info.ExportDLL, info.Exports, info.ExportTotal = peParseExports(fh, pf, dirs[0], st.Size())
	}
	if len(dirs) > 4 && dirs[4].Size != 0 {
		info.HasSignature = true
		info.SignOffset = dirs[4].VirtualAddress
		info.SignSize = dirs[4].Size
	}
	if len(dirs) > 14 {
		info.HasCLR, info.CLRVersion = peCLRInfo(fh, pf, dirs[14], st.Size())
	}
	if entry != 0 {
		if off, ok := peRVAOffset(pf, entry, st.Size()); ok {
			info.EntryOffset = off
			buf := make([]byte, 32)
			n, _ := fh.ReadAt(buf, off)
			info.EntryHex = strings.ToUpper(strings.TrimSpace(fmt.Sprintf("% x", buf[:n])))
		}
	}
	if lastRawEnd > 0 && st.Size() > lastRawEnd {
		info.OverlaySize = st.Size() - lastRawEnd
	}
	// Sample up to 64 MiB for strings, version info and manifest.
	const sampleLimit = 64 << 20
	readSize := st.Size()
	info.SampleNote = ""
	if readSize > sampleLimit {
		readSize = sampleLimit
		info.SampleNote = "strings limited to first 64 MiB"
	}
	sample := make([]byte, readSize)
	if readSize > 0 {
		if n, e := fh.ReadAt(sample, 0); e != nil && n == 0 {
			sample = nil
		} else {
			sample = sample[:n]
		}
	}
	info.Strings, info.StringTotal = peExtractStrings(sample)
	info.PackerHints = peFindHints(sample, info.Sections)
	versionKeys := []string{
		"CompanyName", "FileDescription", "FileVersion", "InternalName",
		"LegalCopyright", "OriginalFilename", "ProductName", "ProductVersion",
	}
	for _, k := range versionKeys {
		if v := peUTF16Value(sample, k); v != "" {
			info.VersionFields = append(info.VersionFields, peVersionField{Key: k, Value: v})
		}
	}
	for _, needle := range [][]byte{[]byte("<requestedExecutionLevel"), []byte{0, '<', 0, 'r', 0, 'e', 0, 'q', 0, 'u', 0, 'e', 0, 's', 0, 't', 0, 'e', 0, 'd', 0, 'E', 0, 'x', 0, 'e', 0, 'c', 0, 'u', 0, 't', 0, 'i', 0, 'o', 0, 'n', 0, 'L', 0, 'e', 0, 'v', 0, 'e', 0, 'l'}} {
		if idx := bytes.Index(sample, needle); idx >= 0 {
			end := idx + 240
			if end > len(sample) {
				end = len(sample)
			}
			seg := sample[idx:end]
			if needle[1] == 0 {
				var sb strings.Builder
				for i := 0; i+1 < len(seg); i += 2 {
					v := binary.LittleEndian.Uint16(seg[i : i+2])
					if v == 0 || v > 0x7f {
						break
					}
					sb.WriteByte(byte(v))
				}
				info.Manifest = strings.TrimSpace(sb.String())
			} else {
				if nl := bytes.IndexAny(seg, "\r\n"); nl >= 0 {
					seg = seg[:nl]
				}
				info.Manifest = strings.TrimSpace(string(seg))
			}
			break
		}
	}
	return info, nil
}

func formatPEInspectionText(p *peInspection) string {
	if p == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Fawusk PE Inspector\n")
	fmt.Fprintf(&b, "File: %s\n", p.Path)
	fmt.Fprintf(&b, "Size: %d bytes\n", p.FileSize)
	format := "PE32 (32-bit)"
	if p.Is64 {
		format = "PE32+ (64-bit)"
	}
	fmt.Fprintf(&b, "Format: %s\n", format)
	fmt.Fprintf(&b, "Machine: %s (0x%04x)\n", p.Machine, p.MachineHex)
	fmt.Fprintf(&b, "Subsystem: %s\n", p.Subsystem)
	if len(p.Characteristics) > 0 {
		fmt.Fprintf(&b, "Characteristics: %s\n", strings.Join(p.Characteristics, ", "))
	}
	if p.Timestamp != 0 {
		fmt.Fprintf(&b, "Timestamp: %s UTC (0x%08x)\n", time.Unix(int64(p.Timestamp), 0).UTC().Format("2006-01-02 15:04:05"), p.Timestamp)
	} else {
		fmt.Fprintf(&b, "Timestamp: not set\n")
	}
	fmt.Fprintf(&b, "Linker: %s\n", p.Linker)
	fmt.Fprintf(&b, "Entry point: RVA 0x%08x", p.EntryRVA)
	if p.EntryOffset > 0 {
		fmt.Fprintf(&b, " (file offset 0x%x)", p.EntryOffset)
	}
	if p.EntryHex != "" {
		fmt.Fprintf(&b, "\nEntry bytes: %s", p.EntryHex)
	}
	b.WriteByte('\n')
	fmt.Fprintf(&b, "Image base: 0x%x\n", p.ImageBase)
	fmt.Fprintf(&b, "Alignment: section 0x%x, file 0x%x\n", p.SectionAlign, p.FileAlign)
	fmt.Fprintf(&b, "Image size: %d bytes, headers: %d bytes\n", p.SizeOfImage, p.SizeOfHeaders)
	fmt.Fprintf(&b, "Checksum: 0x%08x\n", p.Checksum)
	if len(p.DllChar) > 0 {
		fmt.Fprintf(&b, "DLL characteristics: %s\n", strings.Join(p.DllChar, ", "))
	}
	if p.HasSignature {
		fmt.Fprintf(&b, "Digital signature: present (file offset 0x%x, size %d bytes)\n", p.SignOffset, p.SignSize)
	} else {
		fmt.Fprintf(&b, "Digital signature: not present\n")
	}
	if p.HasCLR {
		if p.CLRVersion != "" {
			fmt.Fprintf(&b, "CLR/.NET: yes (runtime %s)\n", p.CLRVersion)
		} else {
			fmt.Fprintf(&b, "CLR/.NET: yes\n")
		}
	} else {
		fmt.Fprintf(&b, "CLR/.NET: no\n")
	}
	if p.OverlaySize > 0 {
		fmt.Fprintf(&b, "Overlay: %d bytes after the last section\n", p.OverlaySize)
	}
	if len(p.PackerHints) > 0 {
		fmt.Fprintf(&b, "Packer hints: %s\n", strings.Join(p.PackerHints, ", "))
	}
	b.WriteString("\n== SECTIONS ==\n")
	for i, s := range p.Sections {
		fmt.Fprintf(&b, "[%02d] %-8s VA=0x%08x VS=0x%08x RAW=0x%08x+0x%08x %-10s entropy=%.2f\n", i, s.Name, s.Virtual, s.VirtualLen, s.RawOffset, s.RawSize, s.Flags, s.Entropy)
	}
	if len(p.DataDirs) > 0 {
		b.WriteString("\n== DATA DIRECTORIES ==\n")
		for _, d := range p.DataDirs {
			fmt.Fprintf(&b, "%-12s RVA=0x%08x size=%d\n", d.Name, d.RVA, d.Size)
		}
	}
	if len(p.VersionFields) > 0 {
		b.WriteString("\n== VERSION INFO ==\n")
		for _, v := range p.VersionFields {
			fmt.Fprintf(&b, "%-18s %s\n", v.Key+":", v.Value)
		}
	}
	if p.Manifest != "" {
		b.WriteString("\n== MANIFEST ==\n")
		b.WriteString(p.Manifest)
		b.WriteByte('\n')
	}
	if len(p.Imports) > 0 {
		fmt.Fprintf(&b, "\n== IMPORTS (%d DLLs, %d functions) ==\n", len(p.Imports), p.ImportTotal)
		shown := 0
		for _, g := range p.Imports {
			fmt.Fprintf(&b, "%s (%d):\n", g.DLL, g.Total)
			for _, fn := range g.Funcs {
				if shown >= 700 {
					break
				}
				fmt.Fprintf(&b, "  %s\n", fn)
				shown++
			}
			if shown >= 700 {
				fmt.Fprintf(&b, "  ... import list truncated\n")
				break
			}
		}
	}
	if len(p.Exports) > 0 || p.ExportTotal > 0 {
		fmt.Fprintf(&b, "\n== EXPORTS (%d) ==\n", p.ExportTotal)
		if p.ExportDLL != "" {
			fmt.Fprintf(&b, "Library: %s\n", p.ExportDLL)
		}
		for i, n := range p.Exports {
			if i >= 400 {
				break
			}
			fmt.Fprintf(&b, "  %s\n", n)
		}
		if p.ExportTotal > len(p.Exports) {
			fmt.Fprintf(&b, "  ... %d more\n", p.ExportTotal-len(p.Exports))
		}
	}
	if len(p.Strings) > 0 {
		fmt.Fprintf(&b, "\n== STRINGS (first %d of %d) ==\n", len(p.Strings), p.StringTotal)
		for _, s := range p.Strings {
			b.WriteString(s)
			b.WriteByte('\n')
		}
		if p.SampleNote != "" {
			fmt.Fprintf(&b, "Note: %s\n", p.SampleNote)
		}
	}
	return b.String()
}

func isPEFileName(name string) bool {
	return strings.EqualFold(filepathExt(name), ".exe")
}

func filepathExt(name string) string {
	base := name
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}
	if i := strings.LastIndexByte(base, '.'); i >= 0 {
		return base[i:]
	}
	return ""
}

func peHeadMZ(path string) bool {
	f, e := os.Open(path)
	if e != nil {
		return false
	}
	defer f.Close()
	var b [2]byte
	if _, e = f.Read(b[:]); e != nil {
		return false
	}
	return b[0] == 'M' && b[1] == 'Z'
}
