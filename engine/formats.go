package engine

// FormatSpec describes an engine format and its capabilities.
type FormatSpec struct {
	Name        string `json:"name"`
	Kind        Kind   `json:"kind"`
	Read        bool   `json:"read"`
	Write       bool   `json:"write"`
	Streaming   bool   `json:"streaming"`
	Encryption  bool   `json:"encryption"`
	MultiVolume bool   `json:"multi_volume"`
	Recovery    bool   `json:"recovery"`
	Compression string `json:"compression"`
}

// FormatSpecs returns the capability catalog for formats handled by engine.
func FormatSpecs() []FormatSpec {
	return []FormatSpec{
		{Name: "FAW5", Kind: KindFAW5, Read: true, Write: true, Streaming: true, Encryption: true, MultiVolume: true, Recovery: true, Compression: "store/faweng-fe1/zstd"},
		{Name: "FAWARC01", Kind: KindFAWARC, Read: true, Write: true, Streaming: true, Compression: "faweng"},
		{Name: "FAWENG01", Kind: KindFAWENG, Read: true, Write: true, Streaming: true, Compression: "faweng"},
		{Name: "ZIP", Kind: KindZIP, Read: true, Write: false, Streaming: true, Compression: "store/deflate"},
		{Name: "GZIP", Kind: KindGZIP, Read: false, Write: false, Streaming: true, Compression: "deflate"},
		{Name: "PE", Kind: KindPE, Read: true},
		{Name: "ELF", Kind: KindELF, Read: true},
		{Name: "PDF", Kind: KindPDF, Read: true},
		{Name: "OLE2", Kind: KindOLE2, Read: true},
	}
}

// CodecInfo is an alias for a registered codec capability description.
type CodecInfo = CodecCapability
