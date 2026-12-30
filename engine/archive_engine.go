package engine

import (
	"io"

	"engine/v2/archive"
)

// FawArchive is an opened FAWARC archive.
type FawArchive = archive.Archive

// FawArchiveEntry describes one archive entry.
type FawArchiveEntry = archive.Entry

// FawArchiveOptions configures FAWARC packing and opening.
type FawArchiveOptions = archive.Options

// FawArchiveExtractOptions configures archive extraction.
type FawArchiveExtractOptions = archive.ExtractOptions

// FawArchiveExtractLimits bounds archive extraction.
type FawArchiveExtractLimits = archive.ExtractLimits

// FawArchiveSelector selects archive entries by pattern.
type FawArchiveSelector = archive.Selector

// FawArchivePlan reports a pack plan without writing output.
type FawArchivePlan = archive.PlanReport

// OpenFawArchive opens a FAWARC archive from disk.
func OpenFawArchive(path string) (*FawArchive, error) { return archive.Open(path) }

// OpenFawArchiveReaderAt opens a FAWARC archive from a ReaderAt.
func OpenFawArchiveReaderAt(ra io.ReaderAt, size int64) (*FawArchive, error) {
	return archive.OpenReaderAt(ra, size)
}

// PackFawArchive writes a FAWARC archive.
func PackFawArchive(w io.Writer, roots []string, opts FawArchiveOptions) error {
	return archive.Pack(w, roots, opts)
}

// PlanFawArchive plans a FAWARC pack.
func PlanFawArchive(roots []string, opts FawArchiveOptions) (FawArchivePlan, error) {
	return archive.Plan(roots, opts)
}

// DefaultFawArchiveExtractLimits returns default extraction limits.
func DefaultFawArchiveExtractLimits() FawArchiveExtractLimits {
	return archive.DefaultExtractLimits()
}

// ValidateFawArchivePath validates a safe archive entry path.
func ValidateFawArchivePath(p string) error { return archive.ValidatePath(p) }
