package facade

import (
	"engine/v2/archive"
	"engine/v2/faw5"
)

// ConvertOptions controls Convert. Zero values are valid: Format is inferred
// from the destination extension (.zip, .fawarc, .faw5), overwrite is off,
// extraction uses conservative archive.DefaultExtractLimits, and FAW 5 output
// uses DefaultOptions.
type ConvertOptions struct {
	// Format is the target container: "zip", "fawarc" or "faw5". Empty infers
	// it from the destination extension.
	Format string
	// Overwrite allows replacing an existing destination file.
	Overwrite bool
	// Password decrypts an encrypted FAW 5 source archive.
	Password []byte
	// OutputPassword encrypts FAW 5 target output. Nil means no encryption.
	OutputPassword []byte
	// Limits bounds extraction of untrusted source archives.
	Limits archive.ExtractLimits
	// Faw5 options for FAW 5 target output (codec, level, chunk sizes).
	Faw5 faw5.Options
}

// ConvertStats describes a completed Convert operation.
type ConvertStats struct {
	SourceFormat string
	TargetFormat string
	Files        int
	Dirs         int
	RawBytes     uint64
	OutputBytes  uint64
	// OutputPaths lists the written files (a single destination, or the
	// numbered .001... parts when FAW 5 multi-volume output was requested).
	OutputPaths []string
}
