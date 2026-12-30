package facade

// Kind identifies a detected file/container format.
type Kind string

const (
	KindUnknown Kind = "unknown"
	KindFAW5         = "faw5"
	KindFAWARC  Kind = "fawarc01"
	KindFAWENG  Kind = "faweng01"
	KindPE      Kind = "pe"
	KindELF     Kind = "elf"
	KindPDF     Kind = "pdf"
	KindOLE2    Kind = "ole2"
	KindZIP     Kind = "zip"
	KindGZIP    Kind = "gzip"
	KindText    Kind = "text"
	KindBinary  Kind = "binary"
)

// FormatInfo is the result of magic/signature based format detection.
type FormatInfo struct {
	Name      string `json:"name"`
	Kind      Kind   `json:"kind"`
	Container bool   `json:"container"`
	Archive   bool   `json:"archive"`
}

func (f FormatInfo) String() string { return f.Name }

func hasPrefix(data []byte, s string) bool {
	if len(data) < len(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if data[i] != s[i] {
			return false
		}
	}
	return true
}

func hasPrefixBytes(data, prefix []byte) bool {
	if len(data) < len(prefix) {
		return false
	}
	for i := range prefix {
		if data[i] != prefix[i] {
			return false
		}
	}
	return true
}

// DetectFormat detects engine containers, common executable/document/archive
// magic and otherwise falls back to a bounded text/binary heuristic.
func DetectFormat(data []byte) FormatInfo {
	switch {
	case hasPrefix(data, "FAWUSK\r\n"):
		return FormatInfo{Name: "FAW5", Kind: KindFAW5, Container: true, Archive: true}
	case hasPrefix(data, "FAWARC01"):
		return FormatInfo{Name: "FAWARC01", Kind: KindFAWARC, Container: true, Archive: true}
	case hasPrefix(data, "FAWENG01"):
		return FormatInfo{Name: "FAWENG01", Kind: KindFAWENG, Container: true}
	case hasPrefix(data, "\x7fELF"):
		return FormatInfo{Name: "ELF", Kind: KindELF}
	case hasPrefix(data, "%PDF-"):
		return FormatInfo{Name: "PDF", Kind: KindPDF}
	case len(data) >= 2 && data[0] == 'M' && data[1] == 'Z':
		return FormatInfo{Name: "PE", Kind: KindPE}
	case hasPrefixBytes(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}):
		return FormatInfo{Name: "OLE2", Kind: KindOLE2}
	case hasPrefixBytes(data, []byte{'P', 'K', 3, 4}) ||
		hasPrefixBytes(data, []byte{'P', 'K', 5, 6}) ||
		hasPrefixBytes(data, []byte{'P', 'K', 7, 8}):
		return FormatInfo{Name: "ZIP", Kind: KindZIP}
	case len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b:
		return FormatInfo{Name: "GZIP", Kind: KindGZIP}
	}
	if len(data) == 0 {
		return FormatInfo{Name: "unknown", Kind: KindUnknown}
	}
	n := len(data)
	if n > 4096 {
		n = 4096
	}
	for i := 0; i < n; i++ {
		c := data[i]
		if c == 0 {
			return FormatInfo{Name: "binary", Kind: KindBinary}
		}
		if c < 0x20 && c != '\t' && c != '\n' && c != '\r' && c != '\f' && c != '\b' {
			return FormatInfo{Name: "binary", Kind: KindBinary}
		}
	}
	return FormatInfo{Name: "text", Kind: KindText}
}

// DetectFormat detects the format of data using the same rules as the
// package-level DetectFormat.
func (e *Engine) DetectFormat(data []byte) FormatInfo { return DetectFormat(data) }
