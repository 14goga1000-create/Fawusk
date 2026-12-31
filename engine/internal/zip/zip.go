// Package zip implements an original, dependency-free reader and writer for
// ZIP archives (PKWARE APPNOTE 6.3.x).
//
// The reader parses archives from an io.ReaderAt (single-file random access),
// following the central directory as the authoritative source of entry
// metadata. It supports:
//
//   - Stored (method 0) and raw DEFLATE (method 8) entries, decompressed with
//     engine/internal/deflate and verified against the recorded CRC-32 and
//     uncompressed size.
//   - Data descriptors (general purpose flag bit 3), UTF-8 and CP437 names,
//     archive comments, prepended data (self-extracting archives), and Zip64
//     end-of-central-directory records, central directory extras and extras.
//   - Bounded resource use through Options: entry count, per-entry and total
//     declared uncompressed size, name length and compression ratio. Declared
//     sizes are checked while reading the central directory, and actual output
//     is capped at the declared size, so a lying header cannot be used to
//     produce more output than its declared size.
//   - Encrypted entries (traditional, strong encryption and AES method 99) and
//     unsupported compression methods are flagged on File without aborting
//     archive listing; Open reports them with sentinel errors.
//
// The writer produces standard ZIP archives using data descriptors, stored or
// deflated entries, UTF-8 names and Zip64 records when required (or when
// forced through WriterOptions). Output is readable by the standard library
// archive/zip and common ZIP tools.
//
// Not supported: multi-disk/split archives, entry encryption or decryption,
// compression methods other than store and deflate, and decompression of
// entries larger than 2^63-2 bytes. The implementation does not import
// archive/zip, compress/*, hash/* or encoding/binary; tests cross-validate
// against archive/zip.
package zip

import (
	"bytes"
	"engine/v2/internal/errfmt"
	"errors"
	"io"
	"os"
	"strings"
	"time"
)

// Compression methods understood by this package.
const (
	Store   uint16 = 0
	Deflate uint16 = 8
)

// Default limits applied by Options when the corresponding field is zero.
const (
	// DefaultMaxEntries is the default maximum number of central directory
	// entries.
	DefaultMaxEntries = 100000
	// DefaultMaxTotalSize is the default cap (8 GiB) on the sum of declared
	// uncompressed sizes of all entries.
	DefaultMaxTotalSize uint64 = 8 << 30
	// DefaultMaxEntrySize is the default cap (1 GiB) on the declared
	// uncompressed size of a single entry.
	DefaultMaxEntrySize uint64 = 1 << 30
	// DefaultMaxNameLen is the default cap on an entry name's stored length.
	// The ZIP name length field is 16 bits, so the default never rejects a
	// well-formed archive; lower it to tighten the limit.
	DefaultMaxNameLen = 1 << 16
	// DefaultMaxCompressionRatio is the default ratio cap (uncompressed size
	// divided by compressed size). Raw DEFLATE cannot expand data by more than
	// roughly 1032:1, so 1035 does not reject archives produced by valid
	// encoders. Set a smaller value (for example 100) for a stricter zip-bomb
	// guard.
	DefaultMaxCompressionRatio uint64 = 1035
	// compressedOverheadSlack allows for DEFLATE expansion and encryption
	// headers when bounding the declared compressed size by MaxEntrySize.
	compressedOverheadSlack uint64 = 1 << 20
)

// maxCompressedSize bounds declared compressed size independently of
// UncompressedSize so a huge or sparse header cannot force large allocations
// or long decryption work.
func maxCompressedSize(o Options) uint64 {
	limit := o.MaxEntrySize + compressedOverheadSlack
	if limit < o.MaxEntrySize {
		return ^uint64(0)
	}
	return limit
}

// Sentinel errors. Errors returned by this package wrap one of these and can
// be tested with errors.Is.
var (
	// ErrFormat reports a corrupt, truncated or otherwise malformed archive.
	ErrFormat = errors.New("zip: not a valid zip file")
	// ErrChecksum reports a CRC-32 mismatch while reading entry data.
	ErrChecksum = errors.New("zip: checksum error")
	// ErrUnsupported reports a compression method other than Store or Deflate
	// (on Open, or when creating an entry with an unknown method).
	ErrUnsupported = errors.New("zip: unsupported compression method")
	// ErrEncrypted reports an encrypted entry.
	ErrEncrypted = errors.New("zip: entry is encrypted")
	// ErrPassword reports a wrong password for an encrypted entry.
	ErrPassword = errors.New("zip: wrong password")
	// ErrTooManyEntries reports that the archive has more entries than
	// Options.MaxEntries allows.
	ErrTooManyEntries = errors.New("zip: too many entries")
	// ErrEntryTooLarge reports an entry whose declared uncompressed size
	// exceeds Options.MaxEntrySize (or the supported maximum).
	ErrEntryTooLarge = errors.New("zip: entry too large")
	// ErrTotalTooLarge reports that the sum of declared uncompressed sizes
	// exceeds Options.MaxTotalSize.
	ErrTotalTooLarge = errors.New("zip: total uncompressed size too large")
	// ErrNameTooLong reports an entry name longer than Options.MaxNameLen.
	ErrNameTooLong = errors.New("zip: entry name too long")
	// ErrCompressionRatio reports an entry whose declared uncompressed to
	// compressed size ratio exceeds Options.MaxCompressionRatio.
	ErrCompressionRatio = errors.New("zip: compression ratio too high")
	// ErrSizeMismatch reports that entry data does not produce exactly the
	// declared uncompressed size.
	ErrSizeMismatch = errors.New("zip: uncompressed size mismatch")
	// ErrMultiDisk reports a multi-disk (split) archive.
	ErrMultiDisk = errors.New("zip: multi-disk archives are not supported")
	// ErrClosed is returned when reading from or writing to a closed reader,
	// entry or writer.
	ErrClosed = errors.New("zip: reader or writer is closed")
	// ErrInvalidName is returned by the writer for empty names, names
	// containing NUL, or names longer than 65535 bytes.
	ErrInvalidName = errors.New("zip: invalid entry name")
	// ErrEntryOpen is returned when the writer is asked to start or finish an
	// operation while a previously created entry has not been closed.
	ErrEntryOpen = errors.New("zip: entry still open")
	// ErrUnsafePath is returned by SafePath for names that could escape an
	// extraction directory.
	ErrUnsafePath = errors.New("zip: unsafe path")
)

// Options configures resource limits for a Reader. A zero (or, for
// MaxEntries and MaxNameLen, negative) field selects the corresponding
// Default* constant. All limits are enforced while parsing the central
// directory, before any entry data is decompressed.
type Options struct {
	// MaxEntries is the maximum number of entries in the archive.
	MaxEntries int
	// MaxTotalSize caps the sum of declared uncompressed sizes of all entries.
	MaxTotalSize uint64
	// MaxEntrySize caps the declared uncompressed size of a single entry.
	MaxEntrySize uint64
	// MaxNameLen caps the stored length in bytes of an entry name.
	MaxNameLen int
	// MaxCompressionRatio caps UncompressedSize/CompressedSize. Entries with
	// an uncompressed size of zero are exempt. A nonzero uncompressed size
	// with a zero compressed size always exceeds the ratio.
	MaxCompressionRatio uint64
}

func (o Options) withDefaults() Options {
	if o.MaxEntries <= 0 {
		o.MaxEntries = DefaultMaxEntries
	}
	if o.MaxTotalSize == 0 {
		o.MaxTotalSize = DefaultMaxTotalSize
	}
	if o.MaxEntrySize == 0 {
		o.MaxEntrySize = DefaultMaxEntrySize
	}
	if o.MaxNameLen <= 0 {
		o.MaxNameLen = DefaultMaxNameLen
	}
	if o.MaxCompressionRatio == 0 {
		o.MaxCompressionRatio = DefaultMaxCompressionRatio
	}
	return o
}

// File describes one central directory entry. The metadata is read from the
// central directory; entry data is read lazily by Open.
type File struct {
	// Name is the entry name decoded to UTF-8 with backslashes replaced by
	// forward slashes. The name is not cleaned: it may contain "..", leading
	// slashes or drive letters. Use SafePath when extracting.
	Name string
	// RawName is the decoded name before backslash normalization.
	RawName string
	// Method is the compression method: Store (0) or Deflate (8) for
	// supported entries.
	Method uint16
	// Flags is the general purpose bit flag from the central directory.
	Flags uint16
	// CRC32 is the expected CRC-32 (IEEE) of the uncompressed data.
	CRC32 uint32
	// CompressedSize is the size of the entry data as stored in the archive.
	CompressedSize uint64
	// UncompressedSize is the declared size after decompression.
	UncompressedSize uint64
	// Modified is the modified time from the MS-DOS date/time fields, in UTC,
	// or the zero time if the fields are absent or invalid.
	Modified time.Time
	// IsDir reports whether the entry is a directory (its name ends with "/").
	IsDir bool
	// Encrypted reports whether the entry is encrypted (traditional
	// encryption, strong encryption, central directory encryption or AES
	// method 99). Open refuses such entries.
	Encrypted bool
	// Unsupported reports whether Method is not Store or Deflate. Open
	// refuses such entries.
	Unsupported bool
	// ExternalAttrs holds the raw external file attributes from the central
	// directory.
	ExternalAttrs uint32
	// CreatorVersion is the central-directory "version made by" field; the
	// high byte identifies the creating host OS.
	CreatorVersion uint16

	// AES (WinZip AE-1/AE-2) metadata from extra field 0x9901.
	aes         bool
	aesStrength uint8
	aesMethod   uint16
	dosTime     uint16

	zr                *Reader
	localHeaderOffset uint64
}

// Reader reads entries from a ZIP archive backed by an io.ReaderAt. Files and
// Comment are populated from the central directory before NewReader returns.
type Reader struct {
	// Files lists all central directory entries in archive order.
	Files []*File
	// Comment is the archive comment from the end of central directory record.
	Comment string

	r             io.ReaderAt
	size          int64
	baseOffset    int64 // length of any data prepended to the archive
	maxCompressed uint64
	closed        bool
}

// ReadCloser is a Reader that also closes the underlying file opened by
// OpenReader.
type ReadCloser struct {
	*Reader
	closer io.Closer
}

// Close marks the reader closed and closes the underlying file. Open calls on
// files from a closed reader fail with ErrClosed. Close is idempotent.
func (rc *ReadCloser) Close() error {
	if rc == nil || rc.Reader == nil {
		return nil
	}
	if rc.Reader.closed {
		return nil
	}
	rc.Reader.closed = true
	if rc.closer != nil {
		return rc.closer.Close()
	}
	return nil
}

// NewReader reads a ZIP archive from r using default Options.
// size is the number of bytes accessible from r.
func NewReader(r io.ReaderAt, size int64) (*Reader, error) {
	return NewReaderOptions(r, size, Options{})
}

// NewReaderOptions is like NewReader with explicit resource limits.
func NewReaderOptions(r io.ReaderAt, size int64, opts Options) (*Reader, error) {
	if r == nil {
		return nil, errfmt.Errorf("%w: nil reader", ErrFormat)
	}
	if size < 0 {
		return nil, errfmt.Errorf("%w: negative size", ErrFormat)
	}
	resolved := opts.withDefaults()
	de, err := readDirectoryEnd(r, size)
	if err != nil {
		return nil, err
	}
	files, err := readCentralDirectory(r, size, de, resolved)
	if err != nil {
		return nil, err
	}
	zr := &Reader{
		Files:         files,
		Comment:       de.comment,
		r:             r,
		size:          size,
		baseOffset:    de.baseOffset,
		maxCompressed: maxCompressedSize(resolved),
	}
	for _, f := range files {
		f.zr = zr
	}
	return zr, nil
}

// OpenReader opens the named file and reads it as a ZIP archive using default
// Options. The returned ReadCloser closes the file.
func OpenReader(path string) (*ReadCloser, error) {
	return OpenReaderOptions(path, Options{})
}

// OpenReaderOptions is like OpenReader with explicit resource limits.
func OpenReaderOptions(path string, opts Options) (*ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if info.IsDir() {
		f.Close()
		return nil, errfmt.Errorf("%w: %q is a directory", ErrFormat, path)
	}
	zr, err := NewReaderOptions(f, info.Size(), opts)
	if err != nil {
		f.Close()
		return nil, err
	}
	return &ReadCloser{Reader: zr, closer: f}, nil
}

// OpenBytes reads a ZIP archive from an in-memory byte slice using default
// Options.
func OpenBytes(data []byte) (*Reader, error) {
	return OpenBytesOptions(data, Options{})
}

// OpenBytesOptions is like OpenBytes with explicit resource limits.
func OpenBytesOptions(data []byte, opts Options) (*Reader, error) {
	return NewReaderOptions(bytes.NewReader(data), int64(len(data)), opts)
}

// SafePath validates an entry name for extraction below a destination
// directory. It returns a cleaned, relative, slash-separated path that keeps
// the trailing slash of directory entries.
//
// It rejects empty names, NUL bytes, absolute paths (leading slash or
// backslash), paths containing ':' (drive letters and Windows streams), and
// any ".." path element. "." and repeated slashes are dropped.
func SafePath(name string) (string, error) {
	if name == "" {
		return "", errfmt.Errorf("%w: empty name", ErrUnsafePath)
	}
	if strings.IndexByte(name, 0) >= 0 {
		return "", errfmt.Errorf("%w: %q contains NUL", ErrUnsafePath, name)
	}
	norm := strings.ReplaceAll(name, `\`, `/`)
	if strings.HasPrefix(norm, "/") {
		return "", errfmt.Errorf("%w: %q is absolute", ErrUnsafePath, name)
	}
	if strings.IndexByte(norm, ':') >= 0 {
		return "", errfmt.Errorf("%w: %q contains a drive or stream separator", ErrUnsafePath, name)
	}
	isDir := strings.HasSuffix(norm, "/")
	parts := make([]string, 0, 8)
	for _, part := range strings.Split(norm, "/") {
		switch part {
		case "", ".":
			continue
		case "..":
			return "", errfmt.Errorf("%w: %q contains parent directory element", ErrUnsafePath, name)
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "", errfmt.Errorf("%w: %q has no path elements", ErrUnsafePath, name)
	}
	clean := strings.Join(parts, "/")
	if isDir {
		clean += "/"
	}
	return clean, nil
}
