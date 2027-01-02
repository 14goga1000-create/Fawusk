// Package faw5 implements the FAW 5 archive format (Engine 3.0.0).
//
// A FAW 5 archive stores content-defined chunks, deduplicated by SHA-256,
// optionally compressed per chunk (FE1 or Zstandard) and optionally encrypted
// with AES-256-GCM using a key derived by PBKDF2-HMAC-SHA256.
package faw5

import (
	"errors"
	"os"
	"time"
)

// Codec selects the compression codec used for new archives.
type Codec uint8

const (
	CodecAuto Codec = iota
	CodecFE1
	CodecZstd
	CodecStore
)

// Level selects compression effort.
type Level uint8

const (
	LevelFast Level = iota + 1
	LevelBalanced
	LevelBest
)

const (
	Version          = 5
	HeaderSize       = 64
	CryptoHeaderSize = 64
	ChunkEntrySize   = 56
	TrailerSize      = 32
	DefaultChunkMin  = 64 * 1024
	DefaultChunkAvg  = 256 * 1024
	DefaultChunkMax  = 1024 * 1024
	pbkdf2Iterations = 100000
	// maxPBKDF2Iterations bounds the iteration count accepted from
	// untrusted archive headers so Open cannot be turned into a CPU DoS.
	maxPBKDF2Iterations = 600000
)

var (
	ErrPasswordRequired = errors.New("faw5: password required")
	ErrPasswordWrong    = errors.New("faw5: wrong password")
	ErrCorrupt          = errors.New("faw5: corrupt archive")
	ErrNotFound         = errors.New("faw5: entry not found")
	ErrLimit            = errors.New("faw5: limit exceeded")
)

var magic = [8]byte{'F', 'A', 'W', 'U', 'S', 'K', '\r', '\n'}

// Options configures Pack.
type Options struct {
	ChunkMin        int
	ChunkAvg        int
	ChunkMax        int
	Codec           Codec
	Level           Level
	Password        []byte
	VolumeSize      uint64
	RecoveryPercent int
	MaxEntries      int
}

const DefaultMaxEntries = 100000

// OpenOptions configures Open and OpenReaderAt.
type OpenOptions struct {
	Password []byte
}

// Entry describes one archived file or directory.
type Entry struct {
	Name     string
	IsDir    bool
	Size     uint64
	Modified time.Time
	Mode     os.FileMode
}

// Stats reports archive counters.
type Stats struct {
	Files        int
	Dirs         int
	RawBytes     uint64
	UniqueBytes  uint64
	UniqueChunks int
	StoredBytes  uint64
	DedupSaved   uint64
}

// DefaultOptions returns the default packing options (FE1, balanced, FastCDC).
func DefaultOptions() Options {
	return Options{
		ChunkMin: DefaultChunkMin,
		ChunkAvg: DefaultChunkAvg,
		ChunkMax: DefaultChunkMax,
		Codec:    CodecAuto,
		Level:    LevelBalanced,
	}
}

func (o *Options) normalize() error {
	if o.MaxEntries == 0 {
		o.MaxEntries = DefaultMaxEntries
	}
	if o.MaxEntries < 0 {
		return errors.New("faw5: MaxEntries must not be negative")
	}
	if o.ChunkMin == 0 && o.ChunkAvg == 0 && o.ChunkMax == 0 {
		o.ChunkMin, o.ChunkAvg, o.ChunkMax = DefaultChunkMin, DefaultChunkAvg, DefaultChunkMax
	}
	if o.ChunkMin <= 0 || o.ChunkAvg <= 0 || o.ChunkMax <= 0 {
		return errors.New("faw5: chunk sizes must be positive")
	}
	if o.ChunkMin > o.ChunkAvg || o.ChunkAvg > o.ChunkMax {
		return errors.New("faw5: require ChunkMin <= ChunkAvg <= ChunkMax")
	}
	if o.ChunkMax > 16<<20 {
		return errors.New("faw5: ChunkMax too large")
	}
	if o.Codec > CodecStore {
		return errors.New("faw5: unknown codec")
	}
	if o.Level == 0 {
		o.Level = LevelBalanced
	}
	if o.RecoveryPercent < 0 || o.RecoveryPercent > 5 {
		return errors.New("faw5: RecoveryPercent must be 0..5")
	}
	if o.Level < LevelFast || o.Level > LevelBest {
		return errors.New("faw5: unknown level")
	}
	return nil
}
