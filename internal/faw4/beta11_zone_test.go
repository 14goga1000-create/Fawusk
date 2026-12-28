package faw4

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func beta11Archive(t *testing.T, entries []faw4Entry, data []byte) string {
	return beta11ArchiveBlock(t, entries, data, faw4BlockFast)
}

func beta11ArchiveBlock(t *testing.T, entries []faw4Entry, data []byte, blockSize uint32) string {
	t.Helper()
	hdr := &faw4Header{BlockSize: blockSize}
	hb := append([]byte(nil), hdr.build()...)
	hash := sha256.Sum256(data)
	cat := &faw4Catalogue{
		Total:   uint64(len(data)),
		Blocks:  []faw4Block{{Stored: uint64(len(data)), Raw: uint64(len(data)), Codec: faw4CodecRaw, Hash: hash}},
		Entries: entries,
	}
	rawCat, e := encodeFAW4Catalogue(cat)
	if e != nil {
		t.Fatal(e)
	}
	tr := &faw4Trailer{CatalogueOffset: faw4HeaderSize + uint64(len(data)), CatalogueStored: uint64(len(rawCat)), CatalogueCodec: faw4CodecRaw}
	tb := append([]byte(nil), tr.build(hb, rawCat)...)
	all := append(append(append(hb, data...), rawCat...), tb...)
	p := filepath.Join(t.TempDir(), "synthetic.faw")
	if e := os.WriteFile(p, all, 0600); e != nil {
		t.Fatal(e)
	}
	return p
}

func TestBeta11FAW4MissingDirectoryEntry(t *testing.T) {
	data := []byte("hello")
	hash := sha256.Sum256(data)
	entries := []faw4Entry{{archiveEntry: archiveEntry{Name: "sub/hello.txt", Size: uint64(len(data)), SizeKnown: true, Mode: 0644}, Hash: hash, Start: 0}}
	arc := beta11Archive(t, entries, data)
	oldLimit := faw4ExtractCacheLimit
	defer func() { faw4ExtractCacheLimit = oldLimit }()
	for _, tc := range []struct {
		name  string
		limit int64
	}{{"cached", 64 << 20}, {"stream", 1}} {
		t.Run(tc.name, func(t *testing.T) {
			faw4ExtractCacheLimit = tc.limit
			dest := filepath.Join(t.TempDir(), "out")
			if e := unpack(context.Background(), arc, dest, nil); e != nil {
				t.Fatalf("unpack archive with implicit parent dir: %v", e)
			}
			got, e := os.ReadFile(filepath.Join(dest, "sub", "hello.txt"))
			if e != nil || !bytes.Equal(got, data) {
				t.Fatalf("extracted mismatch: %q %v", got, e)
			}
		})
	}
}

type beta11CloseErrWriter struct {
	io.WriteCloser
	err error
}

func (w beta11CloseErrWriter) Close() error {
	_ = w.WriteCloser.Close()
	return w.err
}

type beta11CloseErrSink struct {
	*defaultSink
	security bool
	err      error
}

func (s *beta11CloseErrSink) HasSecurity() bool { return s.security }

func (s *beta11CloseErrSink) File(name string) (io.WriteCloser, error) {
	w, e := s.defaultSink.File(name)
	if e != nil {
		return nil, e
	}
	return beta11CloseErrWriter{w, s.err}, nil
}

func TestBeta11FAW4FileCloseErrorPropagated(t *testing.T) {
	closeErr := errors.New("close failed")
	oldSink := newExtractionSinkFn
	defer func() { newExtractionSinkFn = oldSink }()
	t.Run("general", func(t *testing.T) {
		data := []byte("hello")
		hash := sha256.Sum256(data)
		entries := []faw4Entry{{archiveEntry: archiveEntry{Name: "a.txt", Size: uint64(len(data)), SizeKnown: true}, Hash: hash, Start: 0}}
		arc := beta11Archive(t, entries, data)
		ds, e := newDefaultSink(context.Background(), filepath.Join(t.TempDir(), "out"))
		if e != nil {
			t.Fatal(e)
		}
		defer ds.Cleanup()
		newExtractionSinkFn = func(context.Context, string) (Sink, error) {
			return &beta11CloseErrSink{defaultSink: ds, security: true, err: closeErr}, nil
		}
		dest := filepath.Join(t.TempDir(), "general-out")
		if e := walkFAW4(context.Background(), arc, dest, nil, nil); !errors.Is(e, closeErr) {
			t.Fatalf("close error lost on general path: %v", e)
		}
	})
	t.Run("stream-large", func(t *testing.T) {
		data := bytes.Repeat([]byte{7}, faw4ExtractParallelFileMax+1)
		hash := sha256.Sum256(data)
		entries := []faw4Entry{{archiveEntry: archiveEntry{Name: "big.bin", Size: uint64(len(data)), SizeKnown: true}, Hash: hash, Start: 0}}
		arc := beta11ArchiveBlock(t, entries, data, faw4BlockMax)
		oldLimit := faw4ExtractCacheLimit
		faw4ExtractCacheLimit = 1
		defer func() { faw4ExtractCacheLimit = oldLimit }()
		ds, e := newDefaultSink(context.Background(), filepath.Join(t.TempDir(), "out"))
		if e != nil {
			t.Fatal(e)
		}
		defer ds.Cleanup()
		newExtractionSinkFn = func(context.Context, string) (Sink, error) {
			return &beta11CloseErrSink{defaultSink: ds, err: closeErr}, nil
		}
		dest := filepath.Join(t.TempDir(), "stream-out")
		if e := walkFAW4(context.Background(), arc, dest, nil, nil); !errors.Is(e, closeErr) {
			t.Fatalf("close error lost on stream large path: %v", e)
		}
	})
}

func TestBeta11FAW4PrefetcherPriorityEnabled(t *testing.T) {
	bs := uint64(faw4BlockFast)
	entries := []faw4Entry{
		{archiveEntry: archiveEntry{Name: "a", Size: 1, SizeKnown: true}, Start: 0},
		{archiveEntry: archiveEntry{Name: "b", Size: 1, SizeKnown: true}, Start: bs},
		{archiveEntry: archiveEntry{Name: "c", Size: 1, SizeKnown: true}, Start: bs},
		{archiveEntry: archiveEntry{Name: "d", Size: 1, SizeKnown: true}, Start: bs},
		{archiveEntry: archiveEntry{Name: "e", Size: 1, SizeKnown: true}, Start: 2 * bs},
		{archiveEntry: archiveEntry{Name: "f", Size: 1, SizeKnown: true}, Start: 3 * bs},
	}
	parsed := &faw4Parsed{
		header: faw4Header{BlockSize: faw4BlockFast},
		cat:    &faw4Catalogue{Blocks: make([]faw4Block, 4), Entries: entries},
	}
	pf := newFAW4BlockPrefetcher(context.Background(), parsed, &faw4Source{})
	if pf == nil {
		t.Fatal("prefetcher disabled")
	}
	defer pf.Close()
	pf.keep = true
	if len(pf.priority) != 4 {
		t.Fatalf("priority list not built when keep enabled: %v", pf.priority)
	}
	if pf.priority[0] != 1 {
		t.Fatalf("expected densest block first, got %v", pf.priority)
	}
}
