// Package sevenzip implements a pure-Go reader for 7z archives. It parses
// the 7z container, decodes the supported codecs (Copy, LZMA, LZMA2, BCJ x86,
// BCJ2, Delta, Deflate, BZip2 and Zstandard) and verifies stored CRC32
// checksums.
//
// Encrypted archives are detected and reported through ReadError with
// Encrypted set; passwords are not supported. Codecs that are not implemented
// (AES, PPMd, LZ4, Brotli, non-x86 BCJ variants and unknown IDs) produce a
// descriptive unsupported-coder error.
package sevenzip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"sync"
	"time"
)

var (
	// ErrFormat reports that the input is not a 7z archive.
	ErrFormat = errors.New("sevenzip: not a 7z archive")
	// ErrCorrupt reports malformed, truncated or checksum-failing data.
	ErrCorrupt = errors.New("sevenzip: corrupt archive")
	// ErrUnsupported reports a valid feature that this reader cannot decode.
	ErrUnsupported = errors.New("sevenzip: unsupported feature")
	// ErrEncrypted reports an encrypted header or stream.
	ErrEncrypted = errors.New("sevenzip: encrypted archive")
)

const (
	// maxCacheBytes bounds the total amount of decoded folder data kept in
	// memory across Open calls. Larger folders are decoded on demand and not
	// retained.
	maxCacheBytes = 32 << 20
)

// ReadError describes a failure to read an archive, header or file. When
// Encrypted is true a password is required (and passwords are not supported
// by this package).
type ReadError struct {
	Encrypted bool
	Err       error
}

func (e *ReadError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Encrypted {
		if e.Err != nil {
			return "sevenzip: encrypted archive: " + e.Err.Error()
		}
		return "sevenzip: encrypted archive"
	}
	if e.Err != nil {
		return "sevenzip: read error: " + e.Err.Error()
	}
	return "sevenzip: read error"
}

func (e *ReadError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// File describes one entry of a 7z archive.
type File struct {
	Name             string
	UncompressedSize uint64
	Modified         time.Time // zero if unknown
	Mode             fs.FileMode
	IsDir            bool
	IsSymlink        bool
	IsSpecial        bool // device, fifo, socket or anti item

	folder     int // -1 when the entry has no data stream
	offset     uint64
	size       uint64
	crc        uint32
	crcDefined bool
	reader     *Reader
}

// Reader is an open 7z archive.
type Reader struct {
	File []*File

	password  string
	ra        io.ReaderAt
	size      int64
	streams   *streamsInfo
	folders   []*folder
	subs      []substream
	closer    io.Closer
	cacheMu   sync.Mutex
	cache     map[int][]byte
	cacheSize int64
}

// ReadCloser is an opened archive that also closes the underlying file or
// volume set.
type ReadCloser struct {
	*Reader
}

// Close closes the underlying file(s). It is safe to call more than once.
func (rc *ReadCloser) Close() error {
	if rc == nil || rc.Reader == nil {
		return nil
	}
	return rc.Reader.Close()
}

// Close releases the underlying file or volume set, if any.
func (r *Reader) Close() error {
	if r == nil {
		return nil
	}
	r.cacheMu.Lock()
	closer := r.closer
	r.closer = nil
	r.cache = nil
	r.cacheSize = 0
	r.cacheMu.Unlock()
	if closer != nil {
		return closer.Close()
	}
	return nil
}

// OpenReader opens the 7z archive at path. If path ends with ".001" (for
// example "backup.7z.001") the subsequent volumes .002, .003, ... are opened
// and treated as one contiguous archive. Passing an unsuffixed ".7z" name
// that only exists as split volumes is handled the same way.
type Options struct {
	Password string
}

func OpenReader(path string) (*ReadCloser, error) {
	return OpenReaderOptions(path, Options{})
}

func OpenReaderOptions(path string, opts Options) (*ReadCloser, error) {
	ra, size, closer, err := openArchivePath(path)
	if err != nil {
		return nil, err
	}
	r, err := NewReaderOptions(ra, size, opts)
	if err != nil {
		_ = closer.Close()
		return nil, err
	}
	r.closer = closer
	return &ReadCloser{Reader: r}, nil
}

// NewReader opens a 7z archive from random access data of the given size.
// The Reader does not take ownership of ra and does not close it.
func NewReader(ra io.ReaderAt, size int64) (*Reader, error) {
	return NewReaderOptions(ra, size, Options{})
}

func NewReaderOptions(ra io.ReaderAt, size int64, opts Options) (*Reader, error) {
	if ra == nil {
		return nil, fmt.Errorf("%w: nil reader", ErrFormat)
	}
	if size < 32 {
		return nil, fmt.Errorf("%w: archive too small (%d bytes)", ErrFormat, size)
	}
	hdr := make([]byte, 32)
	n, err := ra.ReadAt(hdr, 0)
	if err != nil && !(err == io.EOF && n == 32) {
		return nil, fmt.Errorf("%w: reading signature header: %v", ErrFormat, err)
	}
	if n != 32 || !validSignature(hdr) {
		return nil, ErrFormat
	}
	if err := checkStartHeaderCRC(hdr); err != nil {
		return nil, err
	}
	nextOff := binary.LittleEndian.Uint64(hdr[12:20])
	nextSize := binary.LittleEndian.Uint64(hdr[20:28])
	nextCRC := binary.LittleEndian.Uint32(hdr[28:32])
	if nextSize > maxHeaderSize {
		return nil, fmt.Errorf("%w: header too large (%d bytes)", ErrCorrupt, nextSize)
	}
	usz := uint64(size)
	if nextOff > usz-32 || nextSize > usz-32-nextOff {
		return nil, fmt.Errorf("%w: header lies outside the archive", ErrCorrupt)
	}
	r := &Reader{ra: ra, size: size, password: opts.Password}
	if nextSize == 0 {
		r.File = []*File{}
		r.streams = &streamsInfo{}
		return r, nil
	}
	hb := make([]byte, int(nextSize))
	hstart := int64(32 + nextOff)
	if n, err := ra.ReadAt(hb, hstart); err != nil && !(err == io.EOF && uint64(n) == nextSize) {
		return nil, fmt.Errorf("%w: reading header: %v", ErrCorrupt, err)
	} else if uint64(n) != nextSize {
		return nil, fmt.Errorf("%w: short header read", ErrCorrupt)
	}
	if crc32.ChecksumIEEE(hb) != nextCRC {
		return nil, fmt.Errorf("%w: next header CRC mismatch", ErrCorrupt)
	}
	ctx := &parseContext{ra: ra, size: size, password: opts.Password}
	hd, err := parseHeader(ctx, hb, 0)
	if err != nil {
		return nil, err
	}
	if err := r.build(hd); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *Reader) build(hd *headerData) error {
	si := hd.streams
	if si == nil {
		si = &streamsInfo{}
	}
	r.streams = si
	r.folders = si.folders
	r.subs = si.subs
	streamFiles := 0
	for _, raw := range hd.files {
		if raw.hasStream {
			streamFiles++
		}
	}
	if streamFiles != len(si.subs) {
		return fmt.Errorf("%w: %d files with streams but %d substreams", ErrCorrupt, streamFiles, len(si.subs))
	}
	r.File = make([]*File, 0, len(hd.files))
	subIdx := 0
	for _, raw := range hd.files {
		f := &File{
			Name:     raw.name,
			Modified: raw.mtime,
			folder:   -1,
			reader:   r,
		}
		var attrDir, attrLink, attrSpecial bool
		if raw.attrsDefined {
			f.Mode, attrDir, attrLink, attrSpecial = modeFromAttrs(raw.attrs)
		}
		if raw.hasStream {
			sub := si.subs[subIdx]
			subIdx++
			f.folder = sub.folder
			f.offset = sub.offset
			f.size = sub.size
			f.UncompressedSize = sub.size
			f.crc = sub.crc
			f.crcDefined = sub.crcDefined
			f.Mode &^= fs.ModeDir
			switch {
			case attrLink:
				f.IsSymlink = true
				f.Mode |= fs.ModeSymlink
			case attrSpecial:
				f.IsSpecial = true
			}
		} else {
			switch {
			case raw.anti:
				f.IsSpecial = true
				f.Mode &^= fs.ModeDir
			case attrLink:
				f.IsSymlink = true
				f.Mode &^= fs.ModeDir
				f.Mode |= fs.ModeSymlink
			case attrSpecial:
				f.IsSpecial = true
			case raw.isEmptyFile:
				if attrDir {
					f.IsDir = true
					f.Mode |= fs.ModeDir
				}
			default:
				f.IsDir = true
				f.Mode |= fs.ModeDir
			}
		}
		r.File = append(r.File, f)
	}
	return nil
}

// modeFromAttrs interprets 7z Windows attributes. When the UNIX extension
// bit (0x8000) is present the upper 16 bits hold a POSIX st_mode.
func modeFromAttrs(attr uint32) (mode fs.FileMode, dir, link, special bool) {
	if attr&0x8000 != 0 {
		unix := attr >> 16
		if unix != 0 {
			mode = fs.FileMode(unix & 0o777)
			if unix&0o4000 != 0 {
				mode |= fs.ModeSetuid
			}
			if unix&0o2000 != 0 {
				mode |= fs.ModeSetgid
			}
			if unix&0o1000 != 0 {
				mode |= fs.ModeSticky
			}
			switch unix & 0xF000 {
			case 0x4000:
				dir = true
				mode |= fs.ModeDir
			case 0xA000:
				link = true
				mode |= fs.ModeSymlink
			case 0x8000, 0:
				if attr&0x10 != 0 {
					dir = true
					mode |= fs.ModeDir
				}
			case 0x6000:
				special = true
				mode |= fs.ModeDevice
			case 0x2000:
				special = true
				mode |= fs.ModeDevice | fs.ModeCharDevice
			case 0x1000:
				special = true
				mode |= fs.ModeNamedPipe
			case 0xC000:
				special = true
				mode |= fs.ModeSocket
			}
			if attr&0x01 != 0 {
				mode &^= 0o222
			}
			return
		}
	}
	if attr&0x10 != 0 {
		dir = true
		mode = fs.ModeDir | 0o777
	} else {
		mode = 0o666
	}
	if attr&0x01 != 0 {
		mode &^= 0o222
	}
	return
}

// loadFolder returns the decoded bytes of folder idx, using a bounded cache.
func (r *Reader) loadFolder(idx int) ([]byte, error) {
	if idx < 0 || idx >= len(r.folders) {
		return nil, fmt.Errorf("%w: file references missing folder", ErrCorrupt)
	}
	r.cacheMu.Lock()
	defer r.cacheMu.Unlock()
	if r.cache != nil {
		if b, ok := r.cache[idx]; ok {
			return b, nil
		}
	}
	b, err := decodeFolderWithPassword(r.ra, r.size, r.streams, idx, maxFolderSize, r.password)
	if err != nil {
		return nil, err
	}
	if len(b) <= maxCacheBytes {
		if r.cache == nil {
			r.cache = make(map[int][]byte)
		}
		if r.cacheSize+int64(len(b)) <= maxCacheBytes {
			r.cache[idx] = b
			r.cacheSize += int64(len(b))
		}
	}
	return b, nil
}

// Open returns a reader over the file's uncompressed bytes. If a CRC is
// stored for the file it is verified when the reader reaches EOF; a mismatch
// is reported as an error from Read. Directories and empty entries yield an
// empty reader. Encrypted or unsupported folders return an error from Open.
func (f *File) Open() (io.ReadCloser, error) {
	if f == nil || f.reader == nil {
		return nil, fmt.Errorf("%w: file is not attached to an archive", ErrCorrupt)
	}
	if f.folder < 0 {
		return io.NopCloser(bytes.NewReader(nil)), nil
	}
	r := f.reader
	if f.folder >= len(r.folders) {
		return nil, fmt.Errorf("%w: file references missing folder", ErrCorrupt)
	}
	if fl := r.folders[f.folder]; fl.encrypted && r.password == "" {
		return nil, &ReadError{Encrypted: true, Err: fmt.Errorf("%w: folder %d uses AES", ErrEncrypted, f.folder)}
	}
	data, err := r.loadFolder(f.folder)
	if err != nil {
		var re *ReadError
		if errors.As(err, &re) {
			return nil, err
		}
		return nil, &ReadError{Err: err}
	}
	if f.offset > uint64(len(data)) || f.size > uint64(len(data))-f.offset {
		return nil, &ReadError{Err: fmt.Errorf("%w: file data outside folder", ErrCorrupt)}
	}
	slice := data[f.offset : f.offset+f.size]
	cr := &crcReader{
		r:     bytes.NewReader(slice),
		h:     crc32.NewIEEE(),
		want:  f.crc,
		check: f.crcDefined,
		size:  int64(len(slice)),
	}
	return cr, nil
}

// crcReader verifies the CRC32 of the data as it is read. The check happens
// as soon as the last declared byte has been consumed, so both io.ReadAll and
// an exact-size io.ReadFull observe a checksum mismatch.
type crcReader struct {
	r *bytes.Reader
	h interface {
		Write([]byte) (int, error)
		Sum32() uint32
	}
	want    uint32
	check   bool
	size    int64
	read    int64
	checked bool
	failed  bool
}

func (c *crcReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.read += int64(n)
		_, _ = c.h.Write(p[:n])
	}
	if !c.checked && c.check && c.read == c.size {
		c.checked = true
		if c.h.Sum32() != c.want {
			c.failed = true
		}
	}
	if c.failed {
		return n, &ReadError{Err: fmt.Errorf("%w: file CRC mismatch", ErrCorrupt)}
	}
	if c.read != c.size && (err == io.EOF || c.read > c.size) {
		return n, &ReadError{Err: fmt.Errorf("%w: file size mismatch", ErrCorrupt)}
	}
	return n, err
}

func (c *crcReader) Close() error { return nil }

func minU64(a, b uint64) uint64 {
	if a < b {
		return a
	}
	return b
}
