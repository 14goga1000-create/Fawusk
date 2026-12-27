package faw4

// Test-only equivalents of the root wrappers used by the FAW 4 tests.
// The production root package supplies these through faw4_bridge.go; package
// tests exercise the same FAW 4 code paths without importing main.

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"fawusk/security/fawsecurity"
)

func archiveVersion(p string) (int, error) {
	f, e := os.Open(faw4FirstInputFile(p))
	if e != nil {
		return 0, e
	}
	defer f.Close()
	var h [10]byte
	n, e := io.ReadFull(f, h[:])
	if n >= 10 && equalBytes(h[:8], fawMagic[:]) {
		v := int(binary.LittleEndian.Uint16(h[8:10]))
		if v < 1 || v > 4 {
			return 0, errors.New(tr("Неподдерживаемая версия архива"))
		}
		return v, nil
	}
	if strings.ToLower(filepath.Ext(p)) == ".faw" {
		return 0, errors.New(tr("Файл .faw не имеет корректной сигнатуры"))
	}
	return 0, nil
}

func scanArchive(ctx context.Context, p string, progress report) ([]archiveEntry, error) {
	version, e := archiveVersion(p)
	if e != nil {
		return nil, e
	}
	if version != 4 {
		return nil, errors.New("test shim: not FAW 4")
	}
	var result []archiveEntry
	visit := func(a archiveEntry) { result = append(result, a) }
	if e := walkFAW4(ctx, p, "", progress, visit); e != nil {
		return nil, e
	}
	return result, nil
}

func unpack(ctx context.Context, path, dest string, progress report) error {
	version, e := archiveVersion(path)
	if e != nil {
		return e
	}
	if version != 4 {
		return errors.New("test shim: not FAW 4")
	}
	return walkFAW4(ctx, path, dest, progress, nil)
}

func pack(ctx context.Context, inputs []string, output, format string, level int, progress report) error {
	switch format {
	case "faw", "faw4":
		return packFAW4(ctx, inputs, output, level, progress)
	case "faw4-zstd", "faw4-lzma2":
		o := faw4OptionsFrom(ctx)
		if strings.TrimSpace(o.Codec) == "" {
			if format == "faw4-zstd" {
				o.Codec = "zstd"
			} else {
				o.Codec = "lzma2"
			}
		}
		return packFAW4(withFAW4Options(ctx, o), inputs, output, level, progress)
	}
	return errors.New("test shim: unsupported format")
}

type avResult struct{}

func secureUnpack(ctx context.Context, p, dest string, progress report) (avResult, error) {
	if e := walkFAW4(ctx, p, "", progress, nil); e != nil {
		return avResult{}, e
	}
	if e := walkFAW4(ctx, p, dest, progress, nil); e != nil {
		return avResult{}, e
	}
	return avResult{}, nil
}

func hashArchive(ctx context.Context, p string) (string, int64, error) {
	paths := faw4InputFiles(p)
	h := sha256.New()
	var total int64
	buf := make([]byte, 128<<10)
	for _, part := range paths {
		if e := check(ctx); e != nil {
			return "", 0, e
		}
		f, e := os.Open(part)
		if e != nil {
			return "", 0, e
		}
		n, ce := io.CopyBuffer(h, f, buf)
		fe := f.Close()
		if ce != nil {
			return "", 0, ce
		}
		if fe != nil {
			return "", 0, fe
		}
		total += n
	}
	return hex.EncodeToString(h.Sum(nil)), total, nil
}

func extractSelected(ctx context.Context, archive, name, tempRoot string, progress report) (string, error) {
	if e := os.MkdirAll(tempRoot, 0700); e != nil {
		return "", e
	}
	prev := selectedNameFn
	selectedNameFn = func(context.Context) string { return name }
	defer func() { selectedNameFn = prev }()
	dest := filepath.Join(tempRoot, "content")
	if e := walkFAW4(ctx, archive, dest, progress, nil); e != nil {
		return "", e
	}
	p := filepath.Join(dest, filepath.FromSlash(name))
	if _, e := os.Lstat(p); e != nil {
		return "", e
	}
	return p, nil
}

type FawReader struct {
	Path    string
	Version int
}

func NewFawReader(p string) (*FawReader, error) {
	v, e := archiveVersion(p)
	if e != nil {
		return nil, e
	}
	if v != 4 {
		return nil, errors.New("test shim: not FAW 4")
	}
	return &FawReader{Path: p, Version: v}, nil
}

func (r *FawReader) List(ctx context.Context) ([]archiveEntry, error) {
	return scanArchive(ctx, r.Path, nil)
}

type shimTempReadCloser struct {
	io.ReadCloser
	dir string
}

func (r *shimTempReadCloser) Close() error {
	e := r.ReadCloser.Close()
	os.RemoveAll(r.dir)
	return e
}

func (r *FawReader) ReadAll(ctx context.Context, open func(archiveEntry) (io.WriteCloser, error), progress report) error {
	entries, e := r.List(ctx)
	if e != nil {
		return e
	}
	dir, e := os.MkdirTemp("", "faw4-reader-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	dest := filepath.Join(dir, "out")
	if e := walkFAW4(ctx, r.Path, dest, progress, nil); e != nil {
		return e
	}
	for _, a := range entries {
		if a.Directory || a.Symlink {
			continue
		}
		w, e := open(a)
		if e != nil {
			return e
		}
		f, e := os.Open(filepath.Join(dest, filepath.FromSlash(a.Name)))
		if e != nil {
			w.Close()
			return e
		}
		_, ce := io.Copy(w, f)
		f.Close()
		we := w.Close()
		if ce != nil {
			return ce
		}
		if we != nil {
			return we
		}
	}
	return nil
}

func (r *FawReader) OpenEntry(ctx context.Context, name string) (io.ReadCloser, error) {
	dir, e := os.MkdirTemp("", "faw4-open-*")
	if e != nil {
		return nil, e
	}
	p, e := extractSelected(ctx, r.Path, name, dir, nil)
	if e != nil {
		os.RemoveAll(dir)
		return nil, e
	}
	f, e := os.Open(p)
	if e != nil {
		os.RemoveAll(dir)
		return nil, e
	}
	return &shimTempReadCloser{ReadCloser: f, dir: dir}, nil
}

func (r *FawReader) Entries(ctx context.Context) ([]fawsecurity.Entry, error) {
	entries, e := r.List(ctx)
	if e != nil {
		return nil, e
	}
	out := make([]fawsecurity.Entry, 0, len(entries))
	hashes := map[string]string{}
	cat, e := readFAW4Catalogue(ctx, r.Path)
	if e != nil {
		return nil, e
	}
	for _, a := range cat.Entries {
		if !a.Directory && !a.Symlink {
			hashes[a.Name] = hex.EncodeToString(a.Hash[:])
		}
	}
	encrypted := archiveNeedsPassword(r.Path)
	for _, entry := range entries {
		a := entry
		item := fawsecurity.Entry{Path: a.Name, Size: int64(a.Size), Directory: a.Directory, Encrypted: encrypted, SHA256: hashes[a.Name]}
		if !a.Directory {
			item.Open = func(ctx context.Context) (io.ReadCloser, error) { return r.OpenEntry(ctx, a.Name) }
		}
		out = append(out, item)
	}
	return out, nil
}
