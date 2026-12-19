package main

// TAR archives and single-stream compressors (gzip, bzip2, xz, zstd).
// A compressed TAR payload (.tar.gz/.tgz/.tar.xz/...) is listed and unpacked
// as a TAR; any other compressed stream is exposed as one entry named after
// the file without its compression suffix.
import (
	"archive/tar"
	"bufio"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"
)

type closerList []io.Closer

func (c *closerList) add(x io.Closer) { *c = append(*c, x) }

func (c closerList) Close() error {
	var first error
	for i := len(c) - 1; i >= 0; i-- {
		if e := c[i].Close(); e != nil && first == nil {
			first = e
		}
	}
	return first
}

type zstdCloser struct{ d *zstd.Decoder }

func (z zstdCloser) Close() error { z.d.Close(); return nil }

// streamEntryName derives the name of a single stream entry from the archive
// file name by removing the compression suffix.
func streamEntryName(path string) string {
	base := filepath.Base(path)
	lower := strings.ToLower(base)
	for _, ext := range []string{".tgz", ".tbz2", ".tbz", ".txz", ".tzst", ".gz", ".bz2", ".xz", ".zst"} {
		if strings.HasSuffix(lower, ext) && len(base) > len(ext) {
			return base[:len(base)-len(ext)]
		}
	}
	return base + ".out"
}

func openStreamExternal(path string, kind int) (externalReader, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	return openStreamExternalFromReader(f, kind, path, closerList{f})
}

// openStreamExternalFromReader is the path-independent core used for ordinary
// archive opening and for nested container bytes/ReaderAt sources. On failure
// it closes every closer accumulated so far.
func openStreamExternalFromReader(src io.Reader, kind int, name string, closers closerList) (externalReader, error) {
	fail := func(e error) (externalReader, error) {
		closers.Close()
		return nil, e
	}
	br := bufio.NewReaderSize(src, 128<<10)
	magic, _ := br.Peek(6)
	codec := ""
	switch {
	case len(magic) >= 2 && magic[0] == 0x1f && magic[1] == 0x8b:
		codec = "gzip"
	case len(magic) >= 3 && magic[0] == 'B' && magic[1] == 'Z' && magic[2] == 'h':
		codec = "bzip2"
	case hasAnyPrefix(magic, "\xfd7zXZ\x00"):
		codec = "xz"
	case hasAnyPrefix(magic, "\x28\xb5\x2f\xfd"):
		codec = "zstd"
	default:
		// No compression signature: the extension declared the kind.
		switch kind {
		case archiveGZ:
			codec = "gzip"
		case archiveBZ2:
			codec = "bzip2"
		case archiveXZ:
			codec = "xz"
		case archiveZST:
			codec = "zstd"
		default:
			codec = ""
		}
	}
	var dec io.Reader = br
	switch codec {
	case "gzip":
		gz, ge := gzip.NewReader(br)
		if ge != nil {
			return fail(externalReadError(ge))
		}
		closers.add(gz)
		dec = gz
	case "bzip2":
		dec = bzip2.NewReader(br)
	case "xz":
		xr, xe := xz.NewReader(br)
		if xe != nil {
			return fail(externalReadError(xe))
		}
		dec = xr
	case "zstd":
		zr, ze := zstd.NewReader(br, zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true), zstd.WithDecoderMaxWindow(128<<20), zstd.WithDecoderMaxMemory(256<<20))
		if ze != nil {
			return fail(externalReadError(ze))
		}
		closers.add(zstdCloser{zr})
		dec = zr
	}
	dr := bufio.NewReaderSize(dec, 128<<10)
	peek, _ := dr.Peek(512)
	isTar := len(peek) >= 512 && ((len(peek) >= 265 && string(peek[257:262]) == "ustar") || tarHeaderValid(peek))
	if isTar {
		return &tarExternal{tr: tar.NewReader(dr), closers: closers}, nil
	}
	if codec != "" {
		// A compressed non-TAR payload is one regular file stream.
		return &singleStreamExternal{r: dr, name: streamEntryName(name), closers: closers}, nil
	}
	if kind == archiveTAR {
		// Plain TAR whose header lacks ustar (old v7 or empty); tar.Reader
		// validates the rest and reports an error for non-TAR data.
		return &tarExternal{tr: tar.NewReader(dr), closers: closers}, nil
	}
	return fail(externalReadError(errors.New("unknown archive stream")))
}

type tarExternal struct {
	tr      *tar.Reader
	closers closerList
}

func (t *tarExternal) Next() (archiveEntry, error) {
	for {
		h, e := t.tr.Next()
		if e == io.EOF {
			return archiveEntry{}, io.EOF
		}
		if e != nil {
			return archiveEntry{}, externalReadError(e)
		}
		if h.Size < 0 {
			return archiveEntry{}, externalReadError(errors.New("negative entry size"))
		}
		mod := int64(0)
		known := !h.ModTime.IsZero() && h.ModTime.Unix() != 0
		if known {
			mod = h.ModTime.Unix()
		}
		switch h.Typeflag {
		case tar.TypeXGlobalHeader, tar.TypeXHeader:
			continue
		case tar.TypeDir:
			return archiveEntry{Name: h.Name, Directory: true, Modified: mod, DateKnown: known}, nil
		case tar.TypeReg, tar.TypeRegA:
			if strings.HasSuffix(h.Name, "/") {
				if h.Size != 0 {
					return archiveEntry{}, externalReadError(errors.New("directory entry with data"))
				}
				return archiveEntry{Name: h.Name, Directory: true, Modified: mod, DateKnown: known}, nil
			}
			return archiveEntry{Name: h.Name, Size: uint64(h.Size), SizeKnown: true, Modified: mod, DateKnown: known}, nil
		case tar.TypeSymlink, tar.TypeLink, tar.TypeChar, tar.TypeBlock, tar.TypeFifo:
			return archiveEntry{}, errors.New(tr("Архив содержит ссылку или специальный файл"))
		default:
			return archiveEntry{}, errors.New(tr("TAR-архив с нестандартными записями не поддерживается"))
		}
	}
}

func (t *tarExternal) Open() (io.ReadCloser, error) { return io.NopCloser(t.tr), nil }
func (t *tarExternal) Random() bool                 { return false }
func (t *tarExternal) Close() error                 { return t.closers.Close() }

type singleStreamExternal struct {
	r       io.Reader
	name    string
	closers closerList
	opened  bool
	done    bool
}

func (s *singleStreamExternal) Next() (archiveEntry, error) {
	if s.opened {
		return archiveEntry{}, io.EOF
	}
	s.opened = true
	return archiveEntry{Name: s.name, SizeKnown: false}, nil
}

func (s *singleStreamExternal) Open() (io.ReadCloser, error) {
	if s.done {
		return nil, io.EOF
	}
	s.done = true
	return io.NopCloser(s.r), nil
}
func (s *singleStreamExternal) Random() bool { return false }
func (s *singleStreamExternal) Close() error { return s.closers.Close() }
