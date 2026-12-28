package engine

// CodecCapability describes one built-in codec without exposing internals.
type CodecCapability struct {
	Name      string `json:"name"`
	Encode    bool   `json:"encode"`
	Decode    bool   `json:"decode"`
	Streaming bool   `json:"streaming"`
	Integrity bool   `json:"integrity"`
	Version   string `json:"version,omitempty"`
}

// CodecCapabilities returns a read-only snapshot of built-in codec support.
func CodecCapabilities() []CodecCapability {
	return []CodecCapability{
		{Name: "faweng", Encode: true, Decode: true, Streaming: true, Integrity: true, Version: "1"},
		{Name: "deflate", Encode: true, Decode: true, Streaming: true, Integrity: true, Version: "1"},
		{Name: "lzma2", Encode: true, Decode: true, Streaming: true, Integrity: true, Version: "1"},
		{Name: "xz", Encode: true, Decode: true, Streaming: true, Integrity: true, Version: "1"},
		{Name: "zstd", Encode: true, Decode: true, Streaming: true, Integrity: true, Version: "1"},
		{Name: "zip", Encode: true, Decode: true, Streaming: true, Integrity: true, Version: "1"},
		{Name: "rar", Encode: false, Decode: true, Streaming: false, Integrity: true, Version: "1"},
		{Name: "7z", Encode: false, Decode: true, Streaming: false, Integrity: true, Version: "1"},
	}
}
