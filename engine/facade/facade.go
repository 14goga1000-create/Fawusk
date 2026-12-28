// Package facade implements the unified typed entry point for engine v1.0:
// one Engine exposing AV scanning (bytes, stream, FAWARC01, FAWENG01), FAWARC
// archive packing/extraction and format detection over the typed engine/av and
// engine/archive packages plus the FAWENG01 container core.
//
// The root package engine re-exports this API (engine/facade.go):
// engine.Engine is a type alias for facade.Engine, so consumers normally use
// engine.Default()/engine.New(...) and never import this package directly.
// av/archive import engine/internal/faweng (container core), so the root
// package can import facade without an import cycle. See E13_DESIGN.md.
package facade

import (
	"engine/v2/archive"
	"engine/v2/av"
	"engine/v2/internal/contextx"
	"engine/v2/internal/errcore"
	"engine/v2/internal/iox"
	"engine/v2/internal/pathx"
	"engine/v2/internal/sys"
)

// ErrNotRegularFile is returned when a path expected to be a file is a
// directory or another non-regular file.
var ErrNotRegularFile = errcore.New("engine/facade: not a regular file")

// Config groups the typed sub-engine settings. Zero values select the
// defaults of av.Options and archive.Options.
type Config struct {
	AV      av.Options
	Archive archive.Options
}

// Engine is an immutable, concurrency-safe unified facade. Methods never
// mutate the Engine; per-call state is local.
type Engine struct {
	cfg Config
}

// New creates a facade with the given sub-engine options.
func New(cfg Config) *Engine { return &Engine{cfg: cfg} }

// Default creates a facade with default options.
func Default() *Engine { return New(Config{}) }

// Config returns a copy of the effective configuration.
func (e *Engine) Config() Config {
	if e == nil {
		return Config{}
	}
	return e.cfg
}

func (e *Engine) avOpts() av.Options {
	if e == nil {
		return av.Options{}
	}
	return e.cfg.AV
}

func (e *Engine) archiveOpts() archive.Options {
	if e == nil {
		return archive.Options{}
	}
	return e.cfg.Archive
}

// Scan scans an in-memory input buffer with the configured AV options.
func (e *Engine) Scan(ctx contextx.Context, in av.Input) (av.Report, error) {
	return av.Scan(ctx, in, e.avOpts())
}

// ScanReader scans a streaming input (bounded, memory-friendly) with the
// configured AV options.
func (e *Engine) ScanReader(ctx contextx.Context, in av.InputReader) (av.Report, error) {
	return av.ScanReader(ctx, in, e.avOpts())
}

// ScanFAWARC scans a FAWARC01 archive path with the configured AV options.
func (e *Engine) ScanFAWARC(ctx contextx.Context, path string) (av.Report, error) {
	return av.ScanFAWARC(ctx, path, e.avOpts())
}

// ScanFAWENG scans a FAWENG01 container path with the configured AV options.
func (e *Engine) ScanFAWENG(ctx contextx.Context, path string) (av.Report, error) {
	return av.ScanFAWENG(ctx, path, e.avOpts())
}

// ScanArchive scans a file at path with automatic format dispatch:
// FAWARC01 -> ScanFAWARC, FAWENG01 -> ScanFAWENG, otherwise the file is
// streamed to ScanReader with its base name as the virtual input name.
func (e *Engine) ScanArchive(ctx contextx.Context, path string) (av.Report, error) {
	if ctx == nil {
		ctx = contextx.Background()
	}
	if err := ctx.Err(); err != nil {
		return av.Report{}, err
	}
	f, err := sys.Open(path)
	if err != nil {
		return av.Report{}, err
	}
	var hdr [8]byte
	n, _ := iox.ReadFull(f, hdr[:])
	_ = f.Close()
	info := DetectFormat(hdr[:n])
	switch info.Kind {
	case KindFAWARC:
		return e.ScanFAWARC(ctx, path)
	case KindFAWENG:
		return e.ScanFAWENG(ctx, path)
	}
	f, err = sys.Open(path)
	if err != nil {
		return av.Report{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return av.Report{}, err
	}
	if !st.Mode().IsRegular() {
		return av.Report{}, ErrNotRegularFile
	}
	return e.ScanReader(ctx, av.InputReader{Name: pathx.Base(path), Reader: f, Size: st.Size()})
}

// Pack writes a FAWARC01 archive containing roots to w using the configured
// archive options.
func (e *Engine) Pack(w iox.Writer, roots []string) error {
	if w == nil {
		return errcore.New("engine/facade: nil writer")
	}
	return archive.Pack(w, roots, e.archiveOpts())
}

// Extract opens the FAWARC01 archive at path and extracts it to dst using the
// configured archive options and per-call ExtractOptions. Cancellation is
// checked before opening, after validation and after extraction completes.
func (e *Engine) Extract(ctx contextx.Context, path, dst string, opts archive.ExtractOptions) error {
	if ctx == nil {
		ctx = contextx.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := sys.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return ErrNotRegularFile
	}
	a, err := archive.OpenReaderAtContext(ctx, f, st.Size())
	if err != nil {
		return err
	}
	defer a.Close()
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ExtractTo(dst, opts); err != nil {
		return err
	}
	return ctx.Err()
}
