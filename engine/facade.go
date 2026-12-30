package engine

// Unified facade re-exports: engine.Engine is the typed entry point for v1.0
// over the FAWENG01 container, CustomAV (engine/av) and FAWARC archives
// (engine/archive). Implementation lives in engine/facade.

import (
	"context"

	"engine/v2/facade"
)

// Engine is an immutable, concurrency-safe unified facade.
type Engine = facade.Engine

// Config groups the typed sub-engine settings.
type Config = facade.Config

// Kind identifies a detected file/container format.
type Kind = facade.Kind

// FormatInfo is the result of magic/signature based format detection.
type FormatInfo = facade.FormatInfo

// ErrNotRegularFile is returned when a path expected to be a file is a
// directory or another non-regular file.
var ErrNotRegularFile = facade.ErrNotRegularFile

// Detected format kinds.
const (
	KindUnknown = facade.KindUnknown
	KindFAW5    = facade.KindFAW5
	KindFAWARC  = facade.KindFAWARC
	KindFAWENG  = facade.KindFAWENG
	KindPE      = facade.KindPE
	KindELF     = facade.KindELF
	KindPDF     = facade.KindPDF
	KindOLE2    = facade.KindOLE2
	KindZIP     = facade.KindZIP
	KindGZIP    = facade.KindGZIP
	KindText    = facade.KindText
	KindBinary  = facade.KindBinary
)

// New creates a facade with the given sub-engine options.
func New(cfg Config) *Engine { return facade.New(cfg) }

// Default creates a facade with default options.
func Default() *Engine { return facade.Default() }

// DetectFormat detects engine containers, common executable/document/archive
// magic and otherwise falls back to a bounded text/binary heuristic.
func DetectFormat(data []byte) FormatInfo { return facade.DetectFormat(data) }

// Batch API types for multi-file inspect/verify operations.
type BatchOptions = facade.BatchOptions
type BatchProgress = facade.BatchProgress
type BatchItemResult = facade.BatchItemResult
type BatchResult = facade.BatchResult

// Convert API types for archive conversion/repack operations.
type ConvertOptions = facade.ConvertOptions
type ConvertStats = facade.ConvertStats

// Convert repacks src (ZIP, FAWARC01 or FAW 5) into dst atomically.
func Convert(ctx context.Context, src, dst string, opts ConvertOptions) (ConvertStats, error) {
	return facade.Convert(ctx, src, dst, opts)
}
