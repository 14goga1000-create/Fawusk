package engine

import (
	"io"

	"engine/v2/faw5"
)

// Faw5Codec selects the per-chunk codec for FAW 5 archives.
type Faw5Codec = faw5.Codec

// Faw5Level selects the compression effort for FAW 5 archives.
type Faw5Level = faw5.Level

// Faw5Options configures FAW 5 packing.
type Faw5Options = faw5.Options

// Faw5OpenOptions configures opening encrypted FAW 5 archives.
type Faw5OpenOptions = faw5.OpenOptions

// Faw5Entry describes one file or directory in a FAW 5 archive.
type Faw5Entry = faw5.Entry

// Faw5Stats reports archive or pack statistics.
type Faw5Stats = faw5.Stats

// Faw5ExtractOptions configures safe FAW 5 extraction.
type Faw5ExtractOptions = faw5.ExtractOptions

// Faw5ExtractLimits bounds extraction work.
type Faw5ExtractLimits = faw5.ExtractLimits

// Faw5ChangeKind identifies an FAW 5 update operation.
type Faw5ChangeKind = faw5.ChangeKind

// Faw5Change describes one add, replace, delete or rename operation.
type Faw5Change = faw5.Change

// Faw5UpdateOptions configures FAW 5 updates.
type Faw5UpdateOptions = faw5.UpdateOptions

// Faw5UpdateStats reports chunk reuse during FAW 5 updates.
type Faw5UpdateStats = faw5.UpdateStats

// Faw5RecoveryStats reports recovery results.
type Faw5RecoveryStats = faw5.RecoveryStats

// Faw5Archive is an opened FAW 5 archive.
type Faw5Archive = faw5.Archive

const (
	Faw5CodecAuto     = faw5.CodecAuto
	Faw5CodecFE1      = faw5.CodecFE1
	Faw5CodecZstd     = faw5.CodecZstd
	Faw5CodecStore    = faw5.CodecStore
	Faw5LevelFast     = faw5.LevelFast
	Faw5LevelBalanced = faw5.LevelBalanced
	Faw5LevelBest     = faw5.LevelBest

	Faw5ChangeAdd     = faw5.ChangeAdd
	Faw5ChangeReplace = faw5.ChangeReplace
	Faw5ChangeDelete  = faw5.ChangeDelete
	Faw5ChangeRename  = faw5.ChangeRename
)

// Faw5DefaultOptions returns default FAW 5 packing options.
func Faw5DefaultOptions() Faw5Options { return faw5.DefaultOptions() }

// Faw5Pack packs roots into a FAW 5 archive.
func Faw5Pack(dst io.Writer, roots []string, opts Faw5Options) (Faw5Stats, error) {
	return faw5.Pack(dst, roots, opts)
}

// Faw5Open opens a FAW 5 archive or multi-volume set.
func Faw5Open(path string, opts Faw5OpenOptions) (*Faw5Archive, error) {
	return faw5.Open(path, opts)
}

// Faw5OpenReaderAt opens a FAW 5 archive from a ReaderAt.
func Faw5OpenReaderAt(ra io.ReaderAt, size int64, opts Faw5OpenOptions) (*Faw5Archive, error) {
	return faw5.OpenReaderAt(ra, size, opts)
}

// Faw5PackVolumes packs roots into a numbered multi-volume set.
func Faw5PackVolumes(base string, roots []string, opts Faw5Options) (Faw5Stats, []string, error) {
	return faw5.PackVolumes(base, roots, opts)
}

// Faw5RecoverFile repairs a FAW 5 archive with recovery records in place.
func Faw5RecoverFile(path string, opts ...Faw5OpenOptions) (Faw5RecoveryStats, error) {
	return faw5.RecoverFile(path, opts...)
}

// Faw5VolumePaths returns canonical paths for count volumes.
func Faw5VolumePaths(base string, count int) []string { return faw5.VolumePaths(base, count) }

// Faw5VolumeCount counts consecutive existing volumes.
func Faw5VolumeCount(base string) int { return faw5.VolumeCount(base) }

// Faw5IsVolumePath reports whether path looks like a .001 volume.
func Faw5IsVolumePath(path string) bool { return faw5.IsVolumePath(path) }
