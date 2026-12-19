package main

// Native RAR reader (RAR 1.5-4.x and RAR 5.x, including solid and multi-volume
// archives) via the pure-Go rardecode library. No WinRAR/UnRAR is started.
import (
	"errors"
	"io"
	"os"
	"strings"

	"github.com/nwaples/rardecode/v2"
)

type rarStream interface {
	io.Reader
	Next() (*rardecode.FileHeader, error)
}

type rarExternal struct {
	rc     rarStream
	closer io.Closer
	cur    archiveEntry
}

func rarError(e error) error {
	if e == nil {
		return nil
	}
	if errors.Is(e, rardecode.ErrArchiveEncrypted) || errors.Is(e, rardecode.ErrArchivedFileEncrypted) || errors.Is(e, rardecode.ErrBadPassword) || errors.Is(e, rardecode.ErrCorruptEncryptData) {
		return encryptedArchiveError()
	}
	return externalReadError(e)
}

func openRARExternal(p string) (externalReader, error) {
	rc, e := rardecode.OpenReader(p, rardecode.MaxDictionarySize(1<<30), rardecode.BufferSize(128<<10))
	if e != nil {
		return nil, rarError(e)
	}
	return &rarExternal{rc: rc, closer: rc}, nil
}

// openRARExternalAt opens a single-volume RAR archive from random-access bytes
// or a private Temp file without requiring a path. Multi-volume RAR series
// remain supported by the path-based openRARExternal used for top-level files.
func openRARExternalAt(ra io.ReaderAt, size int64) (externalReader, error) {
	if size < 0 {
		return nil, externalReadError(errors.New("negative RAR size"))
	}
	src := io.NewSectionReader(ra, 0, size)
	rc, e := rardecode.NewReader(src, rardecode.MaxDictionarySize(1<<30), rardecode.BufferSize(128<<10))
	if e != nil {
		return nil, rarError(e)
	}
	return &rarExternal{rc: rc}, nil
}

func (r *rarExternal) Next() (archiveEntry, error) {
	h, e := r.rc.Next()
	if e == io.EOF {
		return archiveEntry{}, io.EOF
	}
	if e != nil {
		return archiveEntry{}, rarError(e)
	}
	if h.LinkType != rardecode.LinkTypeNone || h.Mode()&os.ModeSymlink != 0 {
		return archiveEntry{}, errors.New(tr("Архив содержит ссылку или специальный файл"))
	}
	mod := int64(0)
	known := !h.ModificationTime.IsZero() && h.ModificationTime.Unix() != 0
	if known {
		mod = h.ModificationTime.Unix()
	}
	if h.IsDir {
		r.cur = archiveEntry{Name: h.Name, Directory: true, Modified: mod, DateKnown: known}
		return r.cur, nil
	}
	if h.Encrypted {
		return archiveEntry{}, encryptedArchiveError()
	}
	if h.UnPackedSize < 0 {
		return archiveEntry{}, externalReadError(errors.New("negative entry size"))
	}
	r.cur = archiveEntry{Name: h.Name, Size: uint64(h.UnPackedSize), SizeKnown: !h.UnKnownSize, Modified: mod, DateKnown: known}
	return r.cur, nil
}

// Open returns the sequential RAR reader itself: the current entry ends with
// io.EOF (and triggers the CRC/checksum verification). The wrapper's Close is
// a no-op so the archive stays open for Next.
func (r *rarExternal) Open() (io.ReadCloser, error) {
	if r.cur.Directory {
		return io.NopCloser(strings.NewReader("")), nil
	}
	return io.NopCloser(r.rc), nil
}
func (r *rarExternal) Random() bool { return false }
func (r *rarExternal) Close() error {
	if r.closer != nil {
		return r.closer.Close()
	}
	return nil
}
