package main

import "context"

// ArchiveFormatCapabilities describes operations implemented by a format.
// It is intentionally small and typed so CLI/UI code does not duplicate
// format feature tables.
type ArchiveFormatCapabilities struct {
	Format              string
	Version             int
	Codecs              []string
	CanEncrypt          bool
	EncryptsCatalogue   bool
	CanRecover          bool
	CanSplitVolumes     bool
	PreservesSymlinks   bool
	PreservesUnixMode   bool
	PreservesModTime    bool
	StreamingExtraction bool
}

// FAW4ArchiveStats contains validated catalogue and container statistics.
type FAW4ArchiveStats = faw4ArchiveStats

// FAW4VerifyReport is the detailed result of a read-only full verification.
type FAW4VerifyReport = faw4VerifyReport

// FAW4RepairPlan describes what an explicit repair would restore without
// modifying the archive.
type FAW4RepairPlan = faw4RepairPlan

// FAW4Capabilities returns the capabilities of the frozen FAW 4 v1 format.
func FAW4Capabilities() ArchiveFormatCapabilities {
	c := faw4FormatCapabilities()
	return ArchiveFormatCapabilities{
		Format:              c.Format,
		Version:             c.Version,
		Codecs:              append([]string(nil), c.Codecs...),
		CanEncrypt:          c.Encryption,
		EncryptsCatalogue:   c.EncryptedCatalogue,
		CanRecover:          c.Recovery,
		CanSplitVolumes:     c.MultiVolume,
		PreservesSymlinks:   c.Symlinks,
		PreservesUnixMode:   c.UnixMode,
		PreservesModTime:    c.ModificationTime,
		StreamingExtraction: c.StreamingExtraction,
	}
}

// InspectFAW4 returns validated catalogue/container statistics without
// decoding payload blocks. Password is required only for encrypted archives.
func InspectFAW4(ctx context.Context, path, password string) (FAW4ArchiveStats, error) {
	return inspectFAW4(withFAW4Options(ctx, faw4Options{Password: password}), path)
}

// VerifyFAW4 performs a read-only single-pass payload verification.
func VerifyFAW4(ctx context.Context, path, password string, progress report) (FAW4VerifyReport, error) {
	return verifyFAW4(withFAW4Options(ctx, faw4Options{Password: password}), path, progress)
}

// PreviewFAW4Repair validates the recovery record and reports how many slices
// an explicit repair would restore. It never writes the archive.
func PreviewFAW4Repair(ctx context.Context, path string) (FAW4RepairPlan, error) {
	return previewFAW4Repair(ctx, path)
}
