package main

// Native 7z reader (LZMA/LZMA2/BCJ/BCJ2/PPMd/Deflate/BZip2/Brotli/LZ4/Zstd
// coders supported by the pure-Go sevenzip library). No 7-Zip executable is
// started. Multi-volume archives named .7z.001 are followed automatically.
import (
	"errors"
	"io"
	"io/fs"
	"strings"

	"github.com/bodgit/sevenzip"
)

type sevenZipExternal struct {
	r      *sevenzip.Reader
	closer io.Closer
	i      int
	cur    *sevenzip.File
	dir    bool
}

func sevenZipError(e error) error {
	if e == nil {
		return nil
	}
	var re *sevenzip.ReadError
	if errors.As(e, &re) && re.Encrypted {
		return encryptedArchiveError()
	}
	msg := strings.ToLower(e.Error())
	if strings.Contains(msg, "encrypt") || strings.Contains(msg, "password") {
		return encryptedArchiveError()
	}
	return externalReadError(e)
}

func open7zExternal(p string) (externalReader, error) {
	rc, e := sevenzip.OpenReader(p)
	if e != nil {
		return nil, sevenZipError(e)
	}
	return &sevenZipExternal{r: &rc.Reader, closer: rc}, nil
}

// open7zExternalAt opens a 7z archive from random-access bytes or a private
// Temp file. Multi-volume .7z.001 series remain handled by open7zExternal.
func open7zExternalAt(ra io.ReaderAt, size int64) (externalReader, error) {
	r, e := sevenzip.NewReader(ra, size)
	if e != nil {
		return nil, sevenZipError(e)
	}
	return &sevenZipExternal{r: r}, nil
}

func (z *sevenZipExternal) Next() (archiveEntry, error) {
	if z.i >= len(z.r.File) {
		return archiveEntry{}, io.EOF
	}
	f := z.r.File[z.i]
	z.i++
	z.cur = f
	mode := f.Mode()
	dir := mode.IsDir() || strings.HasSuffix(f.Name, "/")
	if !dir && mode&fs.ModeSymlink != 0 {
		return archiveEntry{}, errors.New(tr("Архив содержит ссылку или специальный файл"))
	}
	if !dir && mode&(fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket|fs.ModeCharDevice) != 0 {
		return archiveEntry{}, errors.New(tr("Архив содержит ссылку или специальный файл"))
	}
	mod := int64(0)
	known := !f.Modified.IsZero() && f.Modified.Unix() != 0
	if known {
		mod = f.Modified.Unix()
	}
	if dir {
		z.dir = true
		return archiveEntry{Name: f.Name, Directory: true, Modified: mod, DateKnown: known}, nil
	}
	z.dir = false
	return archiveEntry{Name: f.Name, Size: f.UncompressedSize, SizeKnown: true, Modified: mod, DateKnown: known}, nil
}

func (z *sevenZipExternal) Open() (io.ReadCloser, error) {
	if z.cur == nil || z.dir {
		return io.NopCloser(strings.NewReader("")), nil
	}
	rc, e := z.cur.Open()
	if e != nil {
		return nil, sevenZipError(e)
	}
	return rc, nil
}
func (z *sevenZipExternal) Random() bool { return true }
func (z *sevenZipExternal) Close() error {
	if z.closer != nil {
		return z.closer.Close()
	}
	return nil
}
