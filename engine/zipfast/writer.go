package zipfast

import (
	"io"
	"os"
	"time"

	izip "engine/v2/internal/zip"
)

// Compression level constants for WriterOptions.Level.
const (
	LevelDefault = 0
	LevelFastest = 1
	LevelBest    = 9
)

// WriterOptions configures ZIP writing.
type WriterOptions struct {
	// Level selects DEFLATE effort: 0 default, 1 fastest, 3..9 best.
	Level int
}

// Writer writes a ZIP archive to a file.
type Writer struct {
	f      *os.File
	w      *izip.Writer
	closed bool
	err    error
}

// Create creates a ZIP archive with default options.
func Create(path string) (*Writer, error) {
	return CreateWithOptions(path, WriterOptions{})
}

// CreateWithOptions creates a ZIP archive with explicit options.
func CreateWithOptions(path string, opts WriterOptions) (*Writer, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	w := izip.NewWriterOptions(f, izip.WriterOptions{Level: opts.Level})
	return &Writer{f: f, w: w}, nil
}

// CreateLevel creates a ZIP archive with an explicit DEFLATE level
// (LevelFastest for the fast CLI mode).
func CreateLevel(path string, level int) (*Writer, error) {
	return CreateWithOptions(path, WriterOptions{Level: level})
}

// CreateFast creates a ZIP archive using the fastest DEFLATE level.
func CreateFast(path string) (*Writer, error) {
	return CreateWithOptions(path, WriterOptions{Level: LevelFastest})
}

// Add writes a complete entry from memory using default attributes.
func (w *Writer) Add(name string, data []byte, method uint16, modified time.Time) error {
	return w.add(name, data, method, modified, 0)
}

// AddMode writes a complete entry from memory with explicit mode attributes.
func (w *Writer) AddMode(name string, data []byte, method uint16, modified time.Time, mode os.FileMode) error {
	return w.add(name, data, method, modified, modeExternalAttrs(mode))
}

func (w *Writer) add(name string, data []byte, method uint16, modified time.Time, extAttrs uint32) error {
	if w == nil || w.closed {
		return izip.ErrClosed
	}
	if w.err != nil {
		return w.err
	}
	fw, err := w.w.CreateAttrs(name, method, modified, extAttrs)
	if err != nil {
		w.err = err
		return err
	}
	if len(data) > 0 {
		if _, err := fw.Write(data); err != nil {
			fw.Close()
			w.err = err
			return err
		}
	}
	if err := fw.Close(); err != nil {
		w.err = err
		return err
	}
	return nil
}

// Create opens a streaming entry writer using default attributes.
func (w *Writer) Create(name string, method uint16, modified time.Time) (io.WriteCloser, error) {
	return w.create(name, method, modified, 0)
}

// CreateMode opens a streaming entry writer with explicit mode attributes.
func (w *Writer) CreateMode(name string, method uint16, modified time.Time, mode os.FileMode) (io.WriteCloser, error) {
	return w.create(name, method, modified, modeExternalAttrs(mode))
}

func (w *Writer) create(name string, method uint16, modified time.Time, extAttrs uint32) (io.WriteCloser, error) {
	if w == nil || w.closed {
		return nil, izip.ErrClosed
	}
	if w.err != nil {
		return nil, w.err
	}
	fw, err := w.w.CreateAttrs(name, method, modified, extAttrs)
	if err != nil {
		w.err = err
		return nil, err
	}
	return fw, nil
}

// Close finishes and closes the archive file.
func (w *Writer) Close() error {
	if w == nil || w.closed {
		return nil
	}
	w.closed = true
	err := w.w.Close()
	cerr := w.f.Close()
	if err == nil {
		err = cerr
	}
	if err == nil {
		err = w.err
	}
	return err
}
