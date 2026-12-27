package facade

import "engine/v2/internal/errcore"

// ErrNotArchiveContainer is returned by Verify for files that are not a
// FAWARC archive container.
var ErrNotArchiveContainer = errcore.New("engine/facade: not an archive container")

// ErrInspectLimit is returned when Inspect/Verify exceeds caller limits.
var ErrInspectLimit = errcore.New("engine/facade: inspection limit exceeded")

// InspectOptions bounds Inspect and Verify work. Zero values use defaults.
type InspectOptions struct {
	MaxEntries    int
	MaxTotalBytes uint64
}

func (o InspectOptions) normalized() InspectOptions {
	if o.MaxEntries <= 0 {
		o.MaxEntries = 100000
	}
	if o.MaxTotalBytes == 0 {
		o.MaxTotalBytes = 1 << 40
	}
	return o
}

// InspectReport is a read-only summary of a file or FAWARC container.
type InspectReport struct {
	Path      string         `json:"path"`
	Size      int64          `json:"size"`
	Format    FormatInfo     `json:"format"`
	Files     int            `json:"files,omitempty"`
	Dirs      int            `json:"dirs,omitempty"`
	TotalSize uint64         `json:"total_size,omitempty"`
	Limits    InspectOptions `json:"limits"`
}
