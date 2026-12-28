package faw4

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
)

// Capabilities describes stable FAW 4 v1 format features. It is metadata for
// callers planning an operation; changing these values does not change the
// on-disk format.
type Capabilities struct {
	Format              string
	Version             int
	Codecs              []string
	Encryption          bool
	EncryptedCatalogue  bool
	Recovery            bool
	MultiVolume         bool
	Symlinks            bool
	UnixMode            bool
	ModificationTime    bool
	StreamingExtraction bool
}

// FormatCapabilities returns a fresh value so callers may safely modify the
// Codecs slice.
func FormatCapabilities() Capabilities {
	return Capabilities{
		Format:              "FAW 4",
		Version:             faw4Version,
		Codecs:              []string{"raw", "zstd", "lzma2"},
		Encryption:          true,
		EncryptedCatalogue:  true,
		Recovery:            true,
		MultiVolume:         true,
		Symlinks:            true,
		UnixMode:            true,
		ModificationTime:    true,
		StreamingExtraction: true,
	}
}

// ArchiveStats contains catalogue and container statistics without decoding
// file payloads.
type ArchiveStats struct {
	Entries          int
	Files            int
	Directories      int
	Symlinks         int
	Blocks           int
	Volumes          int
	UncompressedSize uint64
	StoredSize       uint64
	CatalogueSize    uint64
	RecoverySize     uint64
	BlockSize        uint32
	Encrypted        bool
	HasRecovery      bool
	CodecRawBlocks   int
	CodecZstdBlocks  int
	CodecLZMA2Blocks int
}

// VerifyReport is the detailed result of one full, read-only verification.
// Verify never auto-repairs or writes the archive.
type VerifyReport struct {
	Stats         ArchiveStats
	BlocksChecked int
	FilesChecked  int
	BytesChecked  uint64
}

// RepairPlan is a read-only recovery preview. RepairableSlices is the number
// of data/parity slices an explicit RepairArchive call would write.
type RepairPlan struct {
	HasRecovery      bool
	RecoveryPercent  int
	SliceSize        int
	Stripes          int
	ProtectedBytes   uint64
	RepairableSlices int
}

func statsFromParsed(src *faw4Source, parsed *faw4Parsed) ArchiveStats {
	s := ArchiveStats{
		Entries:          len(parsed.cat.Entries),
		Blocks:           len(parsed.cat.Blocks),
		Volumes:          len(src.files),
		UncompressedSize: parsed.cat.Total,
		StoredSize:       uint64(src.Size()),
		CatalogueSize:    parsed.trailer.CatalogueStored,
		RecoverySize:     parsed.trailer.RecoveryStored,
		BlockSize:        parsed.header.BlockSize,
		Encrypted:        parsed.header.Flags&faw4FlagEncrypted != 0,
		HasRecovery:      parsed.header.Flags&faw4FlagRecovery != 0,
	}
	for _, entry := range parsed.cat.Entries {
		switch {
		case entry.Directory:
			s.Directories++
		case entry.Symlink:
			s.Symlinks++
		default:
			s.Files++
		}
	}
	for _, block := range parsed.cat.Blocks {
		switch block.Codec {
		case faw4CodecRaw:
			s.CodecRawBlocks++
		case faw4CodecZstd:
			s.CodecZstdBlocks++
		case faw4CodecXZ:
			s.CodecLZMA2Blocks++
		}
	}
	return s
}

// Inspect validates the header, trailer and catalogue and returns statistics
// without decoding payload blocks.
func Inspect(ctx context.Context, path string) (ArchiveStats, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	src, err := openFAW4Source(path)
	if err != nil {
		return ArchiveStats{}, err
	}
	defer src.Close()
	parsed, err := readFAW4Parsed(ctx, src, faw4OptionsFrom(ctx).Password)
	if err != nil {
		return ArchiveStats{}, err
	}
	if err := src.ensureUnchanged(); err != nil {
		return ArchiveStats{}, err
	}
	return statsFromParsed(src, parsed), nil
}

type verifyFile struct {
	entry faw4Entry
	hash  hash.Hash
	done  uint64
}

func reportVerifyProgress(progress Report, percent int, text string) {
	defer func() {
		_ = recover()
	}()
	progress(percent, text)
}

// Verify performs one sequential pass over all stored blocks. Each block is
// decoded once and checked against its SHA-256, then the same decoded bytes
// feed per-file SHA-256 checks. This avoids temporary extraction and duplicate
// block decoding when several small files share one solid block.
func Verify(ctx context.Context, path string, progress Report) (VerifyReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if progress == nil {
		progress = func(int, string) {}
	}
	src, err := openFAW4Source(path)
	if err != nil {
		return VerifyReport{}, err
	}
	defer src.Close()
	parsed, err := readFAW4Parsed(ctx, src, faw4OptionsFrom(ctx).Password)
	if err != nil {
		return VerifyReport{}, err
	}
	report := VerifyReport{Stats: statsFromParsed(src, parsed)}
	files := make([]verifyFile, 0, report.Stats.Files)
	for _, entry := range parsed.cat.Entries {
		if !entry.Directory && !entry.Symlink {
			files = append(files, verifyFile{entry: entry, hash: sha256.New()})
		}
	}
	fileIndex := 0
	streamOffset := uint64(0)
	finishFiles := func(limit uint64) error {
		for fileIndex < len(files) && files[fileIndex].entry.Start+files[fileIndex].entry.Size <= limit {
			f := &files[fileIndex]
			if f.done != f.entry.Size || !equalBytes(f.hash.Sum(nil), f.entry.Hash[:]) {
				return fmt.Errorf("%s: %w", f.entry.Name, errors.New(faw4Tr("SHA-256 файла не совпадает")))
			}
			report.FilesChecked++
			fileIndex++
		}
		return nil
	}
	if err := finishFiles(0); err != nil {
		return report, err
	}
	prefetch := newFAW4BlockPrefetcher(ctx, parsed, src)
	defer prefetch.Close()
	for blockIndex := range parsed.cat.Blocks {
		if err := check(ctx); err != nil {
			return report, err
		}
		raw, err := prefetch.get(blockIndex)
		if err != nil {
			return report, err
		}
		pos := 0
		for pos < len(raw) {
			if fileIndex >= len(files) {
				clear(raw)
				return report, errors.New("Повреждён каталог FAW 4")
			}
			f := &files[fileIndex]
			if streamOffset < f.entry.Start {
				clear(raw)
				return report, errors.New("Повреждён каталог FAW 4")
			}
			left := f.entry.Size - f.done
			n := uint64(len(raw) - pos)
			if n > left {
				n = left
			}
			if n > 0 {
				_, _ = f.hash.Write(raw[pos : pos+int(n)])
				f.done += n
				streamOffset += n
				pos += int(n)
				report.BytesChecked += n
			}
			if f.done == f.entry.Size {
				if err := finishFiles(streamOffset); err != nil {
					clear(raw)
					return report, err
				}
			}
		}
		clear(raw)
		report.BlocksChecked++
		reportVerifyProgress(progress, report.BlocksChecked*100/max(1, len(parsed.cat.Blocks)), faw4Tr("Проверка архива…"))
	}
	if err := finishFiles(streamOffset); err != nil {
		return report, err
	}
	if streamOffset != parsed.cat.Total || fileIndex != len(files) {
		return report, errors.New("Повреждён каталог FAW 4")
	}
	if err := src.ensureUnchanged(); err != nil {
		return report, err
	}
	if len(parsed.cat.Blocks) == 0 {
		reportVerifyProgress(progress, 100, faw4Tr("Проверка архива…"))
	}
	return report, nil
}

type faw4ReadOnlyPatcher struct{ *faw4Source }

func (*faw4ReadOnlyPatcher) WriteAt([]byte, int64) (int, error) {
	return 0, errors.New("read-only repair preview")
}

// PreviewRepair validates all recovery metadata and stripes without writing.
func PreviewRepair(ctx context.Context, path string) (RepairPlan, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := check(ctx); err != nil {
		return RepairPlan{}, err
	}
	src, err := openFAW4Source(path)
	if err != nil {
		return RepairPlan{}, err
	}
	defer src.Close()
	if src.Size() < faw4HeaderSize+faw4TrailerSize {
		return RepairPlan{}, errors.New("Повреждён архив FAW 4")
	}
	var trailerRaw [faw4TrailerSize]byte
	if err := faw4ReadFullAt(src, trailerRaw[:], src.Size()-faw4TrailerSize); err != nil {
		return RepairPlan{}, errors.New("Повреждён конец архива FAW 4")
	}
	var trailer faw4Trailer
	if err := trailer.parse(trailerRaw[:]); err != nil {
		return RepairPlan{}, err
	}
	if trailer.RecoveryStored == 0 {
		if err := src.ensureUnchanged(); err != nil {
			return RepairPlan{}, err
		}
		return RepairPlan{}, nil
	}
	info, err := parseFAW4Recovery(src, trailer.RecoveryOffset, trailer.RecoveryStored, uint64(src.Size()))
	if err != nil {
		return RepairPlan{}, err
	}
	planned, err := faw4RepairPass(ctx, &faw4ReadOnlyPatcher{src}, info, false)
	if err != nil {
		return RepairPlan{}, err
	}
	if err := src.ensureUnchanged(); err != nil {
		return RepairPlan{}, err
	}
	return RepairPlan{
		HasRecovery:      true,
		RecoveryPercent:  info.Percent,
		SliceSize:        info.SliceSize,
		Stripes:          len(info.Stripes),
		ProtectedBytes:   info.ProtectedLen,
		RepairableSlices: planned,
	}, nil
}
