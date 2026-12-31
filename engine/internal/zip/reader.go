package zip

import (
	"engine/v2/internal/errfmt"
	"errors"
	"io"

	"engine/v2/internal/checksum"
	"engine/v2/internal/deflate"
	"engine/v2/internal/encode"
)

// maxZeroReads bounds consecutive (0, nil) reads from the decompression
// source before the reader gives up with io.ErrNoProgress.
const maxZeroReads = 100

// Open returns a reader for the entry's uncompressed data. For Store and
// Deflate entries the returned reader decompresses on demand, verifies the
// CRC-32 and uncompressed size when the data is read to io.EOF, and returns
// ErrChecksum, ErrSizeMismatch or an ErrFormat-wrapped error on corruption.
//
// Open returns ErrEncrypted for encrypted entries, ErrUnsupported for methods
// other than Store and Deflate, ErrFormat for a malformed local header, and
// ErrClosed if the Reader came from a closed ReadCloser.
//
// Open may be called multiple times for the same File; each call returns an
// independent reader. Closing the returned reader does not close the
// underlying archive.
func (f *File) Open() (io.ReadCloser, error) {
	return f.OpenPassword("")
}

// OpenPassword opens an entry, decrypting traditional ZipCrypto or WinZip
// AES-256/AES-192/AES-128 entries when password is non-empty. Non-encrypted
// entries ignore password.
func (f *File) OpenPassword(password string) (io.ReadCloser, error) {
	if f == nil || f.zr == nil {
		return nil, errfmt.Errorf("%w: nil file", ErrFormat)
	}
	zr := f.zr
	if zr.closed {
		return nil, ErrClosed
	}
	if f.Encrypted {
		return f.openEncryptedReader(password)
	}
	if f.Method != Store && f.Method != Deflate {
		return nil, errfmt.Errorf("%w: method %d for %q", ErrUnsupported, f.Method, f.Name)
	}
	dataStart, err := f.dataOffset()
	if err != nil {
		return nil, err
	}
	section := io.NewSectionReader(zr.r, dataStart, int64(f.CompressedSize))
	var src io.Reader = section
	var dec io.Closer
	if f.Method == Deflate {
		// Allow one byte past the declared size so that extra decoded output
		// can be distinguished from a clean end of stream and reported as a
		// size mismatch.
		d := deflate.NewReaderOptions(section, deflate.ReaderOptions{MaxOutput: int64(f.UncompressedSize) + 1})
		src = d
		dec = d
	}
	return &fileReader{f: f, src: src, dec: dec}, nil
}

// dataOffset validates the local file header of f and returns the disk offset
// of its data.
func (f *File) dataOffset() (int64, error) {
	zr := f.zr
	if f.localHeaderOffset > uint64(zr.size) {
		return 0, errfmt.Errorf("%w: %q: local header offset out of range", ErrFormat, f.Name)
	}
	off := zr.baseOffset + int64(f.localHeaderOffset)
	if off < 0 || off > zr.size || zr.size-off < localHeaderLen {
		return 0, errfmt.Errorf("%w: %q: truncated local file header", ErrFormat, f.Name)
	}
	var hdr [localHeaderLen]byte
	if err := readAtFull(zr.r, hdr[:], off); err != nil {
		return 0, wrapFormat(errfmt.Errorf("%q: local header: %w", f.Name, err))
	}
	if encode.Uint32LE(hdr[0:]) != sigLocalHeader {
		return 0, errfmt.Errorf("%w: %q: bad local file header signature", ErrFormat, f.Name)
	}
	localFlags := encode.Uint16LE(hdr[6:])
	localMethod := encode.Uint16LE(hdr[8:])
	if localMethod != f.Method {
		return 0, errfmt.Errorf("%w: %q: local header method %d does not match central directory method %d",
			ErrFormat, f.Name, localMethod, f.Method)
	}
	if localFlags&(flagsEncrypted|flagsStrongEncryption|flagsCentralEncrypted) != 0 && !f.Encrypted {
		return 0, errfmt.Errorf("%w: %q: local header is marked encrypted", ErrEncrypted, f.Name)
	}
	nameLen := int64(encode.Uint16LE(hdr[26:]))
	extraLen := int64(encode.Uint16LE(hdr[28:]))
	dataStart := off + localHeaderLen + nameLen + extraLen
	if dataStart < off || dataStart > zr.size {
		return 0, errfmt.Errorf("%w: %q: local header extends past end of archive", ErrFormat, f.Name)
	}
	if f.CompressedSize > uint64(zr.size-dataStart) {
		return 0, errfmt.Errorf("%w: %q: compressed data extends past end of archive", ErrFormat, f.Name)
	}
	return dataStart, nil
}

// fileReader streams and validates one entry's uncompressed data.
type fileReader struct {
	f        *File
	src      io.Reader // raw section (Store) or deflate decoder (Deflate)
	dec      io.Closer // non-nil for Deflate
	crc      uint32
	produced uint64
	srcErr   error // deferred error returned together with the previous bytes
	done     bool
	err      error // sticky terminal error once done
	closed   bool
}

func (r *fileReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.closed {
		return 0, ErrClosed
	}
	if r.done {
		if r.err != nil {
			return 0, r.err
		}
		return 0, io.EOF
	}
	zeros := 0
	for {
		if r.srcErr != nil {
			err := r.srcErr
			r.srcErr = nil
			return 0, r.handleSourceEnd(err)
		}
		if r.produced < r.f.UncompressedSize {
			want := r.f.UncompressedSize - r.produced
			n := len(p)
			if uint64(n) > want {
				n = int(want)
			}
			m, err := r.src.Read(p[:n])
			if m > 0 {
				r.crc = checksum.CRC32IEEEUpdate(r.crc, p[:m])
				r.produced += uint64(m)
				if err != nil {
					r.srcErr = err
				}
				return m, nil
			}
			if err == nil {
				zeros++
				if zeros >= maxZeroReads {
					return 0, r.fail(io.ErrNoProgress)
				}
				continue
			}
			return 0, r.handleSourceEnd(err)
		}
		// All declared bytes were produced. Require the source to report a
		// clean end of stream with no additional output.
		var one [1]byte
		m, err := r.src.Read(one[:])
		if m > 0 {
			return 0, r.fail(errfmt.Errorf("%w: %q: data exceeds declared size of %d bytes",
				ErrSizeMismatch, r.f.Name, r.f.UncompressedSize))
		}
		if err == nil {
			zeros++
			if zeros >= maxZeroReads {
				return 0, r.fail(io.ErrNoProgress)
			}
			continue
		}
		if err != io.EOF {
			return 0, r.fail(mapSourceErr(r.f.Name, err))
		}
		return 0, r.finish()
	}
}

// handleSourceEnd processes a terminal source condition: clean EOF verifies
// the produced size and CRC, while any other error is mapped.
func (r *fileReader) handleSourceEnd(err error) error {
	if err == io.EOF {
		if r.produced != r.f.UncompressedSize {
			return r.fail(errfmt.Errorf("%w: %q: got %d bytes, want %d",
				ErrSizeMismatch, r.f.Name, r.produced, r.f.UncompressedSize))
		}
		return r.finish()
	}
	return r.fail(mapSourceErr(r.f.Name, err))
}

func (r *fileReader) finish() error {
	r.done = true
	if r.crc != r.f.CRC32 {
		r.err = errfmt.Errorf("%w: %q: got %08x, want %08x", ErrChecksum, r.f.Name, r.crc, r.f.CRC32)
		return r.err
	}
	r.err = nil
	return io.EOF
}

func (r *fileReader) fail(err error) error {
	r.done = true
	r.err = err
	return err
}

// Close releases the decoder. It is idempotent and does not close the
// underlying archive.
func (r *fileReader) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	if r.dec != nil {
		return r.dec.Close()
	}
	return nil
}

func mapSourceErr(name string, err error) error {
	switch {
	case errors.Is(err, deflate.ErrOutputTooLarge):
		return errfmt.Errorf("%w: %q: decompressed data exceeds declared size", ErrSizeMismatch, name)
	case errors.Is(err, deflate.ErrCorrupt),
		errors.Is(err, deflate.ErrUnexpectedEOF),
		errors.Is(err, deflate.ErrHeader):
		return errfmt.Errorf("%w: %q: %w", ErrFormat, name, err)
	default:
		return err
	}
}
