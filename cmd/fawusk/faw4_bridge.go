package main

import (
	"context"
	"io"
	"time"

	"fawusk/internal/faw4"
)

// Root bridge for the FAW 4 subsystem (internal/faw4). It keeps the historic
// package-level names used by the GUI/CLI/web/archive code and injects the
// root services (settings, CustomAV, preview/sink, work progress).

type (
	faw4Options      = faw4.Options
	faw4Capabilities = faw4.Capabilities
	faw4ArchiveStats = faw4.ArchiveStats
	faw4VerifyReport = faw4.VerifyReport
	faw4RepairPlan   = faw4.RepairPlan
	archiveEntry     = faw4.Entry
	entryVisitor     = faw4.EntryVisitor
	report           = faw4.Report
)

const (
	maxFiles           = faw4.MaxFiles
	maxTotal           = faw4.MaxTotal
	maxSingle          = faw4.MaxSingle
	fawMaxNames        = faw4.MaxNames
	faw4MaxPasswordLen = faw4.MaxPasswordLen
)

var (
	fawMagic                   = faw4.FAWMagic
	errArchivePasswordRequired = faw4.ErrArchivePasswordRequired
	errWrongArchivePassword    = faw4.ErrWrongArchivePassword
	errFAW4NoRecovery          = faw4.ErrNoRecovery
)

func init() {
	faw4.SetHooks(faw4.Hooks{
		Settings: func() faw4.Settings {
			s := currentSettings()
			return faw4.Settings{CPU: s.CPU, MemoryMiB: s.MemoryMiB}
		},
		EmitWorkProgress:        emitWorkProgress,
		BeforeArchivePublish:    beforeArchivePublish,
		SelectedName:            selectedName,
		AVContextActive:         func(ctx context.Context) bool { return avFromContext(ctx) != nil },
		EntryFactoryActive:      func(ctx context.Context) bool { return entryFactory(ctx) != nil },
		ValidateEditionMetadata: validateEditionMetadata,
		NewExtractionSink: func(ctx context.Context, dest string) (faw4.Sink, error) {
			s, e := newExtractionSink(ctx, dest)
			if e != nil || s == nil {
				return nil, e
			}
			return faw4RootSink{s}, nil
		},
	})
}

type faw4RootSink struct{ s *extractionSink }

func (a faw4RootSink) Stage() string           { return a.s.stage }
func (a faw4RootSink) Selected() string        { return a.s.selected }
func (a faw4RootSink) SetSelected(name string) { a.s.selected = name }
func (a faw4RootSink) FilterMatches(name string, directory bool) bool {
	return a.s.filter.matches(name, directory)
}
func (a faw4RootSink) HasFilter() bool   { return a.s.filter != nil }
func (a faw4RootSink) HasSecurity() bool { return a.s.security != nil }
func (a faw4RootSink) SecurityNameSignals(name string) {
	if a.s.security != nil {
		a.s.security.nameSignals(name)
	}
}
func (a faw4RootSink) EntryFactoryActive() bool { return entryFactory(a.s.ctx) != nil }
func (a faw4RootSink) Directory(name string) error {
	return a.s.directory(name)
}
func (a faw4RootSink) File(name string) (io.WriteCloser, error) { return a.s.file(name) }
func (a faw4RootSink) Timestamp(name string, t time.Time) {
	a.s.timestamp(name, t)
}
func (a faw4RootSink) DirectoryTimestamp(name string, t time.Time) {
	a.s.directoryTimestamp(name, t)
}
func (a faw4RootSink) Publish(ctx context.Context) error { return a.s.publish(ctx) }
func (a faw4RootSink) Cleanup()                          { a.s.cleanup() }

func withFAW4Options(ctx context.Context, o faw4Options) context.Context {
	ctx = faw4.WithOptions(ctx, o)
	volumeMB := 0
	if o.VolumeSize > 0 {
		volumeMB = int(o.VolumeSize >> 20)
	}
	if o.Password != "" || o.RecoveryPercent > 0 || volumeMB > 0 {
		ctx = withFAW5PackOptions(ctx, o.Password, o.RecoveryPercent, volumeMB)
	}
	return ctx
}

func faw4OptionsFrom(ctx context.Context) faw4Options { return faw4.OptionsFrom(ctx) }

func packFAW4(ctx context.Context, inputs []string, output string, level int, progress report) error {
	return faw4.Pack(ctx, inputs, output, level, progress)
}

func walkFAW4(ctx context.Context, p, dest string, progress report, visit entryVisitor) error {
	return faw4.Walk(ctx, p, dest, progress, visit)
}

func planFAW4(ctx context.Context, inputs []string, output string) ([]faw4.Item, int64, error) {
	return faw4.Plan(ctx, inputs, output)
}

func faw4RepairArchive(ctx context.Context, path string) (int, error) {
	return faw4.RepairArchive(ctx, path)
}

func faw4Repair(path string) error { return faw4.Repair(path) }

func archiveNeedsPassword(p string) bool { return faw4.NeedsPassword(p) || faw5ArchiveNeedsPassword(p) }

func faw4InputFiles(p string) []string { return faw4.InputFiles(p) }

func faw4FirstInputFile(p string) string { return faw4.FirstInputFile(p) }

func faw4VolumeSuffix(p string) (string, int, bool) { return faw4.VolumeSuffix(p) }

func readFAW4Catalogue(ctx context.Context, p string) (*faw4.Catalogue, error) {
	return faw4.ReadCatalogue(ctx, p)
}

func faw4FormatCapabilities() faw4Capabilities { return faw4.FormatCapabilities() }

func inspectFAW4(ctx context.Context, p string) (faw4ArchiveStats, error) {
	return faw4.Inspect(ctx, p)
}

func verifyFAW4(ctx context.Context, p string, progress report) (faw4VerifyReport, error) {
	return faw4.Verify(ctx, p, progress)
}

func previewFAW4Repair(ctx context.Context, p string) (faw4RepairPlan, error) {
	return faw4.PreviewRepair(ctx, p)
}
