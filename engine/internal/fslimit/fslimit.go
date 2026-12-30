package fslimit

// ExtractLimits bounds resource use during safe extraction. The zero value
// selects DefaultExtractLimits; a negative field disables that limit.
type ExtractLimits struct {
	MaxFiles      int
	MaxTotalBytes uint64
	MaxEntryBytes uint64
	MaxDepth      int
}

// DefaultExtractLimits returns conservative limits for untrusted archives.
func DefaultExtractLimits() ExtractLimits {
	return ExtractLimits{MaxFiles: 100000, MaxTotalBytes: 64 << 30, MaxEntryBytes: 16 << 30, MaxDepth: 64}
}

// Normalize returns l with unset (zero) fields replaced by defaults.
func (l ExtractLimits) Normalize() ExtractLimits {
	if l.MaxFiles == 0 && l.MaxTotalBytes == 0 && l.MaxEntryBytes == 0 && l.MaxDepth == 0 {
		return DefaultExtractLimits()
	}
	if l.MaxFiles == 0 {
		l.MaxFiles = 100000
	}
	if l.MaxTotalBytes == 0 {
		l.MaxTotalBytes = 64 << 30
	}
	if l.MaxEntryBytes == 0 {
		l.MaxEntryBytes = 16 << 30
	}
	if l.MaxDepth == 0 {
		l.MaxDepth = 64
	}
	return l
}
