package faw4

import (
	"context"
)

// Public API used by the root package through faw4_bridge.go.

type Options = faw4Options

const MaxPasswordLen = faw4MaxPasswordLen

var (
	ErrArchivePasswordRequired = errArchivePasswordRequired
	ErrWrongArchivePassword    = errWrongArchivePassword
	ErrNoRecovery              = errFAW4NoRecovery
)

type Catalogue = faw4Catalogue
type CatalogueEntry = faw4Entry
type Item = faw4Item

func (it faw4Item) IsDir() bool { return it.info.IsDir() }

func WithOptions(ctx context.Context, o Options) context.Context {
	return withFAW4Options(ctx, o)
}

func OptionsFrom(ctx context.Context) Options { return faw4OptionsFrom(ctx) }

func Pack(ctx context.Context, inputs []string, output string, level int, progress Report) error {
	return packFAW4(ctx, inputs, output, level, progress)
}

func Walk(ctx context.Context, path, dest string, progress Report, visit EntryVisitor) error {
	return walkFAW4(ctx, path, dest, progress, visit)
}

func Plan(ctx context.Context, inputs []string, output string) ([]Item, int64, error) {
	return planFAW4(ctx, inputs, output)
}

func RepairArchive(ctx context.Context, path string) (int, error) {
	return faw4RepairArchive(ctx, path)
}

func Repair(path string) error { return faw4Repair(path) }

func NeedsPassword(path string) bool { return archiveNeedsPassword(path) }

func InputFiles(path string) []string { return faw4InputFiles(path) }

func FirstInputFile(path string) string { return faw4FirstInputFile(path) }

func VolumeSuffix(path string) (base string, idx int, ok bool) {
	return faw4VolumeSuffix(path)
}

func ReadCatalogue(ctx context.Context, path string) (*faw4Catalogue, error) {
	return readFAW4Catalogue(ctx, path)
}
