package archive

import "engine/v2/internal/fmtx"

// ExtractLimits bounds resource use during ExtractTo. The zero value selects
// DefaultExtractLimits; a negative field disables that particular limit.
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

type extractBudget struct {
	limits  ExtractLimits
	entries int
	total   uint64
}

func newExtractBudget(l ExtractLimits) *extractBudget {
	return &extractBudget{limits: l.Normalize()}
}

func (b *extractBudget) allow(path string, isDir bool, size uint64) error {
	b.entries++
	if b.limits.MaxFiles > 0 && b.entries > b.limits.MaxFiles {
		return fmtx.Errorf("%w: too many entries", ErrLimit)
	}
	depth := 1
	for i := 0; i < len(path); i++ {
		if path[i] == '/' {
			depth++
		}
	}
	if b.limits.MaxDepth > 0 && depth > b.limits.MaxDepth {
		return fmtx.Errorf("%w: path too deep", ErrLimit)
	}
	if isDir {
		return nil
	}
	if b.limits.MaxEntryBytes > 0 && size > b.limits.MaxEntryBytes {
		return fmtx.Errorf("%w: entry too large", ErrLimit)
	}
	if b.limits.MaxTotalBytes > 0 {
		if size > b.limits.MaxTotalBytes-b.total {
			return fmtx.Errorf("%w: total extracted size exceeded", ErrLimit)
		}
		b.total += size
	}
	return nil
}
