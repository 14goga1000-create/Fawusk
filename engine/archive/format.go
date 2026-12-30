package archive

import (
	"engine/v2/internal/errcore"
	"engine/v2/internal/safepath"
	"engine/v2/internal/sys"
	"engine/v2/internal/timex"

	faweng "engine/v2/internal/faweng"
)

const (
	PackageVersion      = "0.2.0"
	FormatName          = "FAWARC01"
	FormatVersion       = 1
	HeaderSize          = 32
	FooterSize          = 56
	TrailerMagic        = "FAWEND01"
	DefaultMaxEntries   = 100000
	HardMaxEntries      = 1000000
	MaxPathLen          = 4096
	DefaultMaxTotalSize = uint64(1) << 40
	maxIndexBytes       = uint64(256) << 20
)

var (
	ErrCorrupt       = errcore.New("fawarc: corrupt archive")
	ErrUnsafePath    = safepath.ErrUnsafePath
	ErrUnsupported   = errcore.New("fawarc: unsupported entry type")
	ErrLimit         = errcore.New("fawarc: limit exceeded")
	ErrExists        = errcore.New("fawarc: destination exists")
	ErrNotFound      = errcore.New("fawarc: entry not found")
	ErrInvalidOption = errcore.New("fawarc: invalid option")
)

// Options controls packing limits and the underlying FAWENG container.
type Options struct {
	Engine       faweng.Options
	MaxEntries   int
	MaxTotalSize uint64
	MaxFileSize  uint64
	MaxPathLen   int
}

func (o Options) normalized() (Options, error) {
	if o.MaxEntries == 0 {
		o.MaxEntries = DefaultMaxEntries
	}
	if o.MaxEntries < 1 || o.MaxEntries > HardMaxEntries {
		return o, ErrInvalidOption
	}
	if o.MaxTotalSize == 0 {
		o.MaxTotalSize = DefaultMaxTotalSize
	}
	if o.MaxPathLen == 0 {
		o.MaxPathLen = MaxPathLen
	}
	if o.MaxPathLen < 1 || o.MaxPathLen > MaxPathLen {
		return o, ErrInvalidOption
	}
	if o.MaxFileSize == 0 || o.MaxFileSize > o.MaxTotalSize {
		o.MaxFileSize = o.MaxTotalSize
	}
	return o, nil
}

// Entry describes one archived file or directory (metadata only).
type Entry struct {
	Path       string
	Size       uint64
	Mode       sys.FileMode
	ModTime    timex.Time
	IsDir      bool
	SHA256     [32]byte
	DataOffset uint64
}

// Selector chooses entries for extraction. Empty selector matches all entries.
type Selector struct {
	Names    []string // exact archive paths
	Prefixes []string // raw path prefixes
	Dirs     []string // exact directory or its descendants
}

// Match reports whether selector includes the entry.
func (s Selector) Match(e Entry) bool { return s.match(e) }

func (s Selector) match(e Entry) bool {
	if len(s.Names) == 0 && len(s.Prefixes) == 0 && len(s.Dirs) == 0 {
		return true
	}
	for _, n := range s.Names {
		if e.Path == n {
			return true
		}
	}
	for _, p := range s.Prefixes {
		if p != "" && len(e.Path) >= len(p) && e.Path[:len(p)] == p {
			return true
		}
	}
	for _, d := range s.Dirs {
		d = trimSlash(d)
		if d != "" && (e.Path == d || (len(e.Path) > len(d) && e.Path[:len(d)] == d && e.Path[len(d)] == '/')) {
			return true
		}
	}
	return false
}

// ExtractOptions controls filesystem extraction.
type ExtractOptions struct {
	Selector  Selector
	Overwrite bool
	Limits    ExtractLimits
}

// PART_FMT2
