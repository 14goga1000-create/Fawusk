// Package zstd implements an original, dependency-free Zstandard (RFC 8878)
// codec in pure Go.
//
// # Decoder
//
// The decoder supports standard zstd frames produced by common encoders:
// raw, RLE and compressed blocks; raw, RLE, Huffman-compressed and treeless
// literals (Huffman weights carrying both FSE-compressed and direct 4-bit
// encodings, one or four streams); sequences with predefined, RLE,
// FSE-compressed and repeat FSE tables; repeat offsets; content checksums
// (XXH64, low 32 bits); content size validation; skippable frames and
// concatenated frames.
//
// NewReader returns a lazily evaluated io.ReadCloser: frame headers and
// blocks are read on demand, and decoded history is kept in a power-of-two
// ring buffer that grows lazily and never exceeds the frame's window.
// DecodeAll decodes all concatenated frames in memory and can be reused via
// a Decoder obtained from NewDecoder.
//
// DecodeOptions.MaxWindow bounds the accepted frame window (default 128 MiB).
// Frames requiring more return ErrWindowTooLarge.  DecodeOptions.MaxMemory,
// when non-zero, caps the decoded output of DecodeAll (ErrSizeExceeded) and
// bounds decoder allocations: in streaming mode the retained history is
// capped, so frames that need a larger back-reference distance than the cap
// allows return ErrWindowTooLarge.
//
// Limitations: dictionaries are not supported, and a frame that signals a
// non-zero dictionary ID is rejected with a clear error.  Offset codes above
// 31 are rejected (supporting back-references well beyond the default window
// limit).
//
// # Encoder
//
// The encoder produces standard zstd frames with a content checksum.  It uses
// a hash-chain LZ77 match finder bounded by the frame window, raw or RLE
// literals, and sequences encoded with the RFC 8878 predefined FSE tables.
// Blocks are emitted as compressed, raw or RLE blocks, whichever is smallest.
// Encoding levels trade search depth for speed.  EncodeOptions.WindowSize
// requests the maximum back-reference distance; sizes below 1 KiB or above
// 8 MiB are clamped to those bounds, and 0 selects a 1 MiB default.
//
// The frame header produced by the encoder omits Frame_Content_Size so that
// streaming writers can emit the header before the input size is known.
// Streaming Write calls buffer input into blocks of at most 128 KiB (bounded
// by the window); Close finishes the frame and checksum but does not close
// the underlying io.Writer.
package zstd
