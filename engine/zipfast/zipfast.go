// Package zipfast is a small ZIP read/write facade built on the engine's own
// ZIP and DEFLATE implementation, for size-sensitive tools such as the CLI.
package zipfast

import (
	"errors"
	"io"
	"os"
	"time"

	izip "engine/v2/internal/zip"
)

var (
	// ErrNotFound reports an entry name that is not in the archive.
	ErrNotFound = errors.New("zipfast: entry not found")
	// ErrPassword reports a wrong password for an encrypted entry.
	ErrPassword = izip.ErrPassword
	// ErrEncrypted reports an encrypted entry opened without a password.
	ErrEncrypted = izip.ErrEncrypted
)

const (
	MethodStore   uint16 = izip.Store
	MethodDeflate uint16 = izip.Deflate
)

// Entry describes one ZIP entry.
type Entry struct {
	Name           string
	Modified       time.Time
	Method         uint16
	Mode           os.FileMode
	Size           uint64
	CompressedSize uint64
	IsDir          bool
	Encrypted      bool
	AES            bool
}

// Reader is an opened ZIP archive.
type Reader struct {
	rc       *izip.ReadCloser
	password string
}

// Open opens a ZIP archive file.
func Open(path string) (*Reader, error) {
	return OpenWithPassword(path, "")
}

// OpenWithPassword opens a ZIP archive and remembers password for entry reads.
func OpenWithPassword(path, password string) (*Reader, error) {
	rc, err := izip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	return &Reader{rc: rc, password: password}, nil
}

// OpenReaderAt opens a ZIP archive from a random-access reader.
func OpenReaderAt(ra io.ReaderAt, size int64) (*Reader, error) {
	return OpenReaderAtPassword(ra, size, "")
}

// OpenReaderAtPassword opens a ZIP archive from a reader with a password.
func OpenReaderAtPassword(ra io.ReaderAt, size int64, password string) (*Reader, error) {
	r, err := izip.NewReader(ra, size)
	if err != nil {
		return nil, err
	}
	return &Reader{rc: &izip.ReadCloser{Reader: r}, password: password}, nil
}

// Entries returns archive entry metadata in central directory order.
func (r *Reader) Entries() []Entry {
	if r == nil || r.rc == nil || r.rc.Reader == nil {
		return nil
	}
	out := make([]Entry, 0, len(r.rc.Files))
	for _, f := range r.rc.Files {
		out = append(out, Entry{
			Name:           f.Name,
			Modified:       f.Modified,
			Method:         f.Method,
			Mode:           modeFromAttrs(f.CreatorVersion, f.ExternalAttrs, f.IsDir),
			Size:           f.UncompressedSize,
			CompressedSize: f.CompressedSize,
			IsDir:          f.IsDir,
			Encrypted:      f.Encrypted,
			AES:            f.IsAES(),
		})
	}
	return out
}

// Open opens an entry for streaming decompression, using the reader password.
func (r *Reader) Open(name string) (io.ReadCloser, error) {
	return r.OpenPassword(name, r.password)
}

// OpenPassword opens an entry, decrypting ZipCrypto or WinZip AES entries.
func (r *Reader) OpenPassword(name, password string) (io.ReadCloser, error) {
	if r == nil || r.rc == nil || r.rc.Reader == nil {
		return nil, izip.ErrClosed
	}
	var target *izip.File
	for _, f := range r.rc.Files {
		if f.Name == name {
			target = f
			break
		}
	}
	if target == nil {
		return nil, ErrNotFound
	}
	return target.OpenPassword(password)
}

// Close closes the reader and the underlying file.
func (r *Reader) Close() error {
	if r == nil || r.rc == nil {
		return nil
	}
	return r.rc.Close()
}
