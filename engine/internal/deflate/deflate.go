// Package deflate implements an original, dependency-free DEFLATE (RFC 1951)
// decoder and encoder together with zlib (RFC 1950) and gzip (RFC 1952) stream
// wrappers. Implementation files import no compress/* packages and no
// hash/* packages: CRC32, Adler-32 and both Huffman coders live here.
//
// Decoder:
//   - NewReader / NewReaderOptions wrap a raw DEFLATE stream, streaming with a
//     fixed 64 KiB output window plus small tables (bounded memory regardless
//     of input or output size).
//   - DecodeAll decodes a complete raw stream appending to dst. It enforces
//     DefaultMaxOutput (1 GiB) on decoded size unless DecodeAllLimit is used
//     with a different positive limit.
//   - Streaming readers accept all RFC 1951 block types (stored, fixed and
//     dynamic Huffman), overlapping copies, all length/distance codes and
//     are strict about truncated/corrupt data (no panics, no hangs).
//   - NewZlibReader decodes a single zlib member and verifies Adler-32.
//     Preset dictionaries (FDICT) are rejected with ErrDictionary.
//   - NewGzipReader decodes one or more concatenated gzip members, verifies
//     CRC32 and ISIZE of every member, honours FEXTRA/FNAME/FCOMMENT/FHCRC
//     header fields and rejects trailing garbage.
//
// Encoder:
//   - NewWriter returns a streaming raw DEFLATE writer (Write, Flush, Close);
//     Close never closes the underlying writer. EncodeAll is the one-shot
//     form. Level values 0..9 are accepted: 0 (NoCompression) emits stored
//     blocks, 1 (Fastest) is greedy, 2 (Default) uses lazy matching, and
//     3 (Best) as well as 4..9 use the deepest hash chains + lazy matching.
//     Every block is emitted as stored, fixed Huffman or dynamic Huffman,
//     whichever is smallest. The encoder produces valid RFC 1951 streams
//     readable by Go's compress/flate and by this package's decoder.
//   - NewZlibWriter / NewGzipWriter wrap the raw writer with RFC 1950/1952
//     headers and trailers (Adler-32; CRC32 + ISIZE). gzip output uses a
//     minimal 10-byte header.
//
// Streaming readers have no output limit by default (caller controls reads);
// use ReaderOptions.MaxOutput if a decompression-bomb cap is wanted. Streaming
// writers keep only a 64 KiB block, a 32 KiB history window and hash chains in
// memory.
package deflate

import (
	"errors"
	"io"
)

// Sentinel errors returned by this package. Layout errors are wrapped with
// context but always match one of these with errors.Is.
var (
	ErrCorrupt        = errors.New("deflate: corrupt input")
	ErrUnexpectedEOF  = errors.New("deflate: unexpected end of input")
	ErrChecksum       = errors.New("deflate: checksum mismatch")
	ErrHeader         = errors.New("deflate: invalid header")
	ErrDictionary     = errors.New("deflate: preset dictionary not supported")
	ErrOutputTooLarge = errors.New("deflate: output limit exceeded")
	ErrInvalidLevel   = errors.New("deflate: invalid compression level")
	ErrClosed         = errors.New("deflate: reader or writer closed")
	errNilReader      = errors.New("deflate: nil reader")
	errNilWriter      = errors.New("deflate: nil writer")
)

// DefaultMaxOutput is the decoded-size cap used by DecodeAll (1 GiB).
const DefaultMaxOutput int64 = 1 << 30

// DEFLATE format constants.
const (
	windowSize        = 32768
	windowMask        = windowSize - 1
	maxMatchLen       = 258
	minMatchLen       = 3
	maxCodeBits       = 15
	primaryBits       = 9
	primaryMask       = (1 << primaryBits) - 1
	primarySize       = 1 << primaryBits
	huffSubtable      = 16
	literalSymbols    = 286
	distanceSymbols   = 30
	codeLengthSymbols = 19
	blockSize         = 65535
	outBufSize        = 1 << 16
)

// RFC 1951 length and distance tables.
var (
	lengthBase = [29]uint16{
		3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31,
		35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 258,
	}
	lengthExtra = [29]uint8{
		0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2,
		3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 0,
	}
	distBase = [30]uint16{
		1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193,
		257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577,
	}
	distExtra = [30]uint8{
		0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6,
		7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13,
	}
	// codeLengthOrder is the RFC 1951 permutation of the code length alphabet.
	codeLengthOrder = [codeLengthSymbols]int{
		16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15,
	}
)

// bitReader is an LSB-first bit reader over an io.Reader. It owns a small
// input buffer and a 64-bit bit accumulator; bytes are only pulled from the
// underlying reader as needed.
type bitReader struct {
	r          io.Reader
	buf        []byte
	pos, n     int
	bb         uint64
	nb         uint
	srcErr     error
	emptyReads int
}

func newBitReader(r io.Reader) bitReader {
	return bitReader{r: r, buf: make([]byte, 4096)}
}

// more loads bytes into the bit accumulator until it holds more than 56 bits
// or no more input is available. Errors are latched in srcErr.
func (b *bitReader) more() {
	for b.nb <= 56 {
		if b.pos == b.n {
			if b.srcErr != nil {
				return
			}
			n, err := b.r.Read(b.buf)
			if n < 0 {
				n = 0
			}
			if n > len(b.buf) {
				n = len(b.buf)
			}
			if n == 0 {
				if err == nil {
					b.emptyReads++
					if b.emptyReads >= 100 {
						b.srcErr = io.ErrNoProgress
						return
					}
					continue
				}
				b.srcErr = err
				return
			}
			b.emptyReads = 0
			b.pos, b.n = 0, n
			if err != nil {
				b.srcErr = err
			}
		}
		b.bb |= uint64(b.buf[b.pos]) << b.nb
		b.pos++
		b.nb += 8
	}
}

// shortErr reports why fewer bits than requested were available: a real
// underlying read error is propagated, a clean EOF becomes ErrUnexpectedEOF.
func (b *bitReader) shortErr() error {
	if b.srcErr != nil && b.srcErr != io.EOF {
		return b.srcErr
	}
	return ErrUnexpectedEOF
}

func (b *bitReader) readBits(n uint) (uint32, error) {
	if n == 0 {
		return 0, nil
	}
	if b.nb < n {
		b.more()
	}
	if b.nb < n {
		return 0, b.shortErr()
	}
	v := uint32(b.bb) & uint32((uint64(1)<<n)-1)
	b.bb >>= n
	b.nb -= n
	return v, nil
}

// align discards the remaining bits of the current partially consumed byte.
// Because the number of loaded bits is always a multiple of eight, nb&7 is
// exactly the number of padding bits still inside the current byte.
func (b *bitReader) align() {
	if rem := b.nb & 7; rem != 0 {
		b.bb >>= rem
		b.nb -= rem
	}
}

// readAlignedByte reads one byte from a byte-aligned position. It returns
// io.EOF only when the input ends cleanly with no bits left.
func (b *bitReader) readAlignedByte() (byte, error) {
	if b.nb < 8 {
		b.more()
	}
	if b.nb >= 8 {
		v := byte(b.bb)
		b.bb >>= 8
		b.nb -= 8
		return v, nil
	}
	if b.nb != 0 {
		return 0, ErrUnexpectedEOF
	}
	if b.srcErr == nil || b.srcErr == io.EOF {
		return 0, io.EOF
	}
	return 0, b.srcErr
}

// readAlignedFull fills p from a byte-aligned position. Any shortage is an
// error (ErrUnexpectedEOF, io.ErrNoProgress or the underlying read error).
func (b *bitReader) readAlignedFull(p []byte) error {
	i := 0
	for i < len(p) && b.nb >= 8 {
		p[i] = byte(b.bb)
		b.bb >>= 8
		b.nb -= 8
		i++
	}
	for i < len(p) {
		if b.pos < b.n {
			m := copy(p[i:], b.buf[b.pos:b.n])
			b.pos += m
			i += m
			continue
		}
		if b.srcErr != nil {
			return trailerShortErr(b.srcErr)
		}
		if b.nb == 0 {
			n, err := b.r.Read(p[i:])
			if n < 0 {
				n = 0
			}
			if n > len(p)-i {
				n = len(p) - i
			}
			if n > 0 {
				i += n
				b.emptyReads = 0
				if err != nil {
					b.srcErr = err
				}
				continue
			}
			if err == nil {
				b.emptyReads++
				if b.emptyReads >= 100 {
					return io.ErrNoProgress
				}
				continue
			}
			b.srcErr = err
			return trailerShortErr(err)
		}
		// Byte-aligned callers never reach this with a partial byte.
		return ErrUnexpectedEOF
	}
	return nil
}

// trailerShortErr converts a clean EOF while more bytes were required into
// ErrUnexpectedEOF; real read errors pass through unchanged.
func trailerShortErr(err error) error {
	if err == io.EOF {
		return ErrUnexpectedEOF
	}
	return err
}

func eofToUnexpected(err error) error {
	if err == io.EOF {
		return ErrUnexpectedEOF
	}
	return err
}
