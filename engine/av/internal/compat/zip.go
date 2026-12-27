package compat

import (
	"engine/v2/internal/iox"
	"engine/v2/internal/zip"
)

// ZipReader/ZipEntry expose the minimal read-only ZIP surface needed by the
// OOXML analyzer, backed by engine/internal/zip (zero stdlib zip imports in
// production).
type ZipEntry struct {
	Name  string
	isDir bool
	f     *zip.File
}

func (e ZipEntry) IsDir() bool { return e.isDir || e.f.IsDir }

func (e ZipEntry) Encrypted() bool { return e.f.Encrypted }

func (e ZipEntry) Unsupported() bool { return e.f.Unsupported }

func (e ZipEntry) Open() (iox.ReadCloser, error) { return e.f.Open() }

type ZipReader struct {
	files []ZipEntry
}

func (z *ZipReader) Files() []ZipEntry { return z.files }

func OpenZip(r iox.ReaderAt, size int64) (*ZipReader, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	z := &ZipReader{files: make([]ZipEntry, 0, len(zr.Files))}
	for _, f := range zr.Files {
		z.files = append(z.files, ZipEntry{Name: f.Name, isDir: f.IsDir, f: f})
	}
	return z, nil
}
