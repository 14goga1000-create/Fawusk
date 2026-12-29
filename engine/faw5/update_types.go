package faw5

import "io"

// ChangeKind identifies an update operation on an existing FAW 5 archive.
type ChangeKind uint8

const (
	// ChangeAdd adds a new file or directory tree from Source at Path.
	ChangeAdd ChangeKind = iota + 1
	// ChangeReplace replaces an existing file at Path with Source.
	ChangeReplace
	// ChangeDelete removes Path (and descendants when it is a directory).
	ChangeDelete
	// ChangeRename renames Path (and descendants) to NewName.
	ChangeRename
)

// Change is one metadata or content edit. Path is the archive path (for Add an
// empty Path uses the base name of Source); Source is the on-disk source for
// Add and Replace; NewName is the destination for Rename.
type Change struct {
	Kind    ChangeKind
	Path    string
	Source  string
	NewName string
}

// UpdateOptions selects encoding for newly added chunks. Zero fields keep the
// values stored in the source archive.
type UpdateOptions struct {
	ChunkMin int
	ChunkAvg int
	ChunkMax int
	Codec    Codec
	Level    Level
	// RecoveryPercent keeps the source recovery level when zero, enables or
	// overrides it when 1..5, and disables recovery when negative.
	RecoveryPercent int
	// VolumeSize changes the part size for multi-volume UpdateFile targets
	// when non-zero (256..1TiB). Zero preserves the source part size.
	VolumeSize uint64
}

// UpdateStats reports chunk reuse across Update/UpdateFile.
type UpdateStats struct {
	Stats
	ReusedChunks  int
	NewChunks     int
	RemovedChunks int
}

// Update writes a new archive image to dst reusing stored chunks for unchanged
// files instead of repacking them.
func (a *Archive) Update(dst io.Writer, changes []Change, opts UpdateOptions) (UpdateStats, error) {
	return a.update(dst, changes, opts)
}
