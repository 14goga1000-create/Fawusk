package engine

// Root re-exports of the FAWENG01 container core. The implementation lives in
// engine/internal/faweng so that engine/av, engine/archive and engine/facade
// no longer import the root package (breaking the engine -> facade ->
// archive/av -> engine import cycle). All exported names keep their original
// signatures, constants and behaviour.

import (
	"context"
	"io"

	"engine/v2/internal/faweng"
)

// Version is the shared Lawo library prototype version.
const Version = "3.1.0"

// ErrCorrupt reports malformed, truncated or checksum-mismatched Lawo data.
var ErrCorrupt = faweng.ErrCorrupt

// Codec IDs stored in the container block index.
const (
	CodecRaw = faweng.CodecRaw
	CodecFE1 = faweng.CodecFE1
)

// Level selects the FE1 match-search effort.
type Level = faweng.Level

const (
	LevelFast     = faweng.LevelFast
	LevelBalanced = faweng.LevelBalanced
	LevelBest     = faweng.LevelBest
)

// Container wire constants.
const (
	HeaderSize      = faweng.HeaderSize
	FrameHeaderSize = faweng.FrameHeaderSize
	IndexEntrySize  = faweng.IndexEntrySize
	FooterSize      = faweng.FooterSize

	DefaultBlockSize = faweng.DefaultBlockSize
	MaxBlockSize     = faweng.MaxBlockSize
)

var (
	// ErrInvalidOptions reports unsupported block size / level options.
	ErrInvalidOptions = faweng.ErrInvalidOptions
	// ErrOutOfRange reports a block index or raw byte range outside the archive.
	ErrOutOfRange = faweng.ErrOutOfRange
)

// Options configures the engine writer.
type Options = faweng.Options

// BlockInfo describes one independently decodable block in the container.
type BlockInfo = faweng.BlockInfo

// Reader streams raw data out of a FAWENG01 container.
type Reader = faweng.Reader

// Writer is a streaming, deterministic encoder for the FAWENG01 container.
type Writer = faweng.Writer

// Indexed provides random-access reads over a FAWENG01 container.
type Indexed = faweng.Indexed

// EncodeBlock compresses one block with the FE1 codec.
func EncodeBlock(src []byte, level Level) []byte { return faweng.EncodeBlock(src, level) }

// DecodeBlock decodes one FE1 block that must expand to dstLen bytes.
func DecodeBlock(dstLen int, data []byte) ([]byte, error) { return faweng.DecodeBlock(dstLen, data) }

// Compress streams src into an engine container written to dst.
func Compress(dst io.Writer, src io.Reader, opts Options) error {
	return faweng.Compress(dst, src, opts)
}

// Decompress streams an engine container from src into dst.
func Decompress(dst io.Writer, src io.Reader) error { return faweng.Decompress(dst, src) }

// NewWriter writes the container header and starts the block workers.
func NewWriter(w io.Writer, opts Options) (*Writer, error) { return faweng.NewWriter(w, opts) }

// NewReader parses the container header.
func NewReader(r io.Reader) (*Reader, error) { return faweng.NewReader(r) }

// OpenIndexed validates the container and returns an indexed reader.
func OpenIndexed(ra io.ReaderAt, size int64) (*Indexed, error) {
	return faweng.OpenIndexed(ra, size)
}

// OpenIndexedContext is the context-aware form of OpenIndexed.
func OpenIndexedContext(ctx context.Context, ra io.ReaderAt, size int64) (*Indexed, error) {
	return faweng.OpenIndexedContext(ctx, ra, size)
}
