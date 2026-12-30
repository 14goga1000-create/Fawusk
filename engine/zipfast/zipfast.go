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
}

// Reader is an opened ZIP archive.
type Reader struct {
	rc *izip.ReadCloser
}

// Open opens a ZIP archive file.
func Open(path string) (*Reader, error) {
	rc, err := izip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	return &Reader{rc: rc}, nil
}

// OpenReaderAt opens a ZIP archive from a random-access reader.
func OpenReaderAt(ra io.ReaderAt, size int64) (*Reader, error) {
	r, err := izip.NewReader(ra, size)
	if err != nil {
		return nil, err
	}
	return &Reader{rc: &izip.ReadCloser{Reader: r}}, nil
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
		})
	}
	return out
}

// Open opens an entry for streaming decompression.
func (r *Reader) Open(name string) (io.ReadCloser, error) {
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
	return target.Open()
}

// Close closes the reader and the underlying file.
func (r *Reader) Close() error {
	if r == nil || r.rc == nil {
		return nil
	}
	return r.rc.Close()
}
