package engine

// Own 7z engine facade; implementation is private in lawo/internal/sevenzip.

import (
	"io"

	laseven "engine/v2/internal/sevenzip"
)

type (
	SevenZipFile       = laseven.File
	SevenZipReader     = laseven.Reader
	SevenZipReadCloser = laseven.ReadCloser
	SevenZipReadError  = laseven.ReadError
	SevenZipOptions    = laseven.Options
)

var ErrSevenZipUnsupported = laseven.ErrUnsupported

// OpenSevenZipOptions opens a 7z archive path with optional password.
func OpenSevenZipOptions(path string, opts SevenZipOptions) (*SevenZipReadCloser, error) {
	return laseven.OpenReaderOptions(path, opts)
}

// NewSevenZipReaderOptions opens a single-volume 7z archive from random-access data with options.
func NewSevenZipReaderOptions(ra io.ReaderAt, size int64, opts SevenZipOptions) (*SevenZipReader, error) {
	return laseven.NewReaderOptions(ra, size, opts)
}

// OpenSevenZip opens a 7z archive path, following .7z.001/.002... volumes.
func OpenSevenZip(path string) (*SevenZipReadCloser, error) {
	return laseven.OpenReader(path)
}

// NewSevenZipReader opens a single-volume 7z archive from random-access data.
func NewSevenZipReader(ra io.ReaderAt, size int64) (*SevenZipReader, error) {
	return laseven.NewReader(ra, size)
}
