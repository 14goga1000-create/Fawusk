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
)

var ErrSevenZipUnsupported = laseven.ErrUnsupported

// OpenSevenZip opens a 7z archive path, following .7z.001/.002... volumes.
func OpenSevenZip(path string) (*SevenZipReadCloser, error) {
	return laseven.OpenReader(path)
}

// NewSevenZipReader opens a single-volume 7z archive from random-access data.
func NewSevenZipReader(ra io.ReaderAt, size int64) (*SevenZipReader, error) {
	return laseven.NewReader(ra, size)
}
