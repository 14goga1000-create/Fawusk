package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type captureStream struct{ bytes.Buffer }

func (*captureStream) Close() error { return nil }

func TestExternalReaderTARStreamAndList(t *testing.T) {
	dir := t.TempDir()
	tarData := buildTarBytes(t, []tarTestEntry{
		{name: "dir/", dir: true},
		{name: "dir/a.txt", data: "alpha payload"},
		{name: "b.txt", data: "beta"},
	})
	p := filepath.Join(dir, "set.tar.gz")
	if e := os.WriteFile(p, gzipBytes(t, tarData), 0600); e != nil {
		t.Fatal(e)
	}
	r, e := NewExternalReader(p)
	if e != nil {
		t.Fatal(e)
	}
	if r.Kind != archiveGZ || r.FormatName != "gzip" {
		t.Fatalf("kind=%d format=%q", r.Kind, r.FormatName)
	}
	entries, e := r.List(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	m := entryMap(entries)
	if len(entries) != 3 || m["dir"].Directory != true || m["dir/a.txt"].Size != 13 || m["b.txt"].Size != 4 {
		t.Fatalf("entries: %+v", entries)
	}
	var visited []string
	ctx := context.WithValue(context.Background(), avMetadataVisitorKey{}, entryVisitor(func(a archiveEntry) { visited = append(visited, a.Name) }))
	streams := map[string]*captureStream{}
	if e = r.ReadAll(ctx, func(a archiveEntry) (io.WriteCloser, error) {
		w := &captureStream{}
		streams[a.Name] = w
		return w, nil
	}, nil); e != nil {
		t.Fatal(e)
	}
	if len(streams) != 2 || streams["dir/a.txt"].String() != "alpha payload" || streams["b.txt"].String() != "beta" {
		t.Fatalf("streams: %+v", streams)
	}
	if len(visited) != 3 {
		t.Fatalf("metadata visitor got %v, want all 3 entries including the directory", visited)
	}
	// Selected entry streaming returns only the requested file.
	rc, e := r.OpenEntry(context.Background(), "b.txt")
	if e != nil {
		t.Fatal(e)
	}
	got, e := io.ReadAll(rc)
	rc.Close()
	if e != nil || string(got) != "beta" {
		t.Fatalf("OpenEntry: %q %v", got, e)
	}
	for _, bad := range []string{"absent.txt", "dir"} {
		if rc, e = r.OpenEntry(context.Background(), bad); e == nil {
			rc.Close()
			t.Fatalf("OpenEntry(%q) unexpectedly succeeded", bad)
		}
	}
	if e = r.ReadAll(context.Background(), nil, nil); e == nil {
		t.Fatal("nil consumer accepted")
	}
	// Truncated archive: listing or streaming must fail, never return clean data.
	mustB64Bad := gzipBytes(t, tarData)
	mustB64Bad = mustB64Bad[:24]
	bad := filepath.Join(dir, "trunc.tar.gz")
	if e = os.WriteFile(bad, mustB64Bad, 0600); e != nil {
		t.Fatal(e)
	}
	if br, e := NewExternalReader(bad); e == nil {
		if _, le := br.List(context.Background()); le == nil {
			if re := br.ReadAll(context.Background(), func(archiveEntry) (io.WriteCloser, error) { return &captureStream{}, nil }, nil); re == nil {
				t.Fatal("truncated archive produced a clean stream/list")
			}
		}
	}
}

func TestExternalReaderRAR7zISO(t *testing.T) {
	dir := t.TempDir()
	// RAR5: streaming callback receives every regular entry with exact bytes.
	rp := extFixture(t, dir, "rar5_lz.rar", rar5lzB64)
	rr, e := NewExternalReader(rp)
	if e != nil || rr.Kind != archiveRAR || rr.FormatName != "rar" {
		t.Fatalf("rar reader: %+v %v", rr, e)
	}
	streams := map[string]*captureStream{}
	if e = rr.ReadAll(context.Background(), func(a archiveEntry) (io.WriteCloser, error) {
		w := &captureStream{}
		streams[a.Name] = w
		return w, nil
	}, nil); e != nil {
		t.Fatal(e)
	}
	if streams["notes.txt"].String() != "Fawusk native RAR reader test.\nSecond line of plain text." ||
		streams["docs/Readme.txt"].String() != "Subfolder entry: alpha 0.10 archive reader." || streams["data.bin"].Len() != 256 {
		t.Fatalf("rar streams: %+v", streams)
	}
	if rc, e := rr.OpenEntry(context.Background(), "docs/Readme.txt"); e != nil {
		t.Fatalf("rar OpenEntry: %v", e)
	} else {
		got, _ := io.ReadAll(rc)
		rc.Close()
		if string(got) != "Subfolder entry: alpha 0.10 archive reader." {
			t.Fatalf("rar OpenEntry content: %q", got)
		}
	}
	// 7z random-access format: ReadAll + OpenEntry.
	zp := extFixture(t, dir, "copy.7z", sevenCopyB64)
	zr, e := NewExternalReader(zp)
	if e != nil || zr.Kind != archive7z || zr.FormatName != "7z" {
		t.Fatalf("7z reader: %+v %v", zr, e)
	}
	zstreams := map[string]*captureStream{}
	if e = zr.ReadAll(context.Background(), func(a archiveEntry) (io.WriteCloser, error) {
		w := &captureStream{}
		zstreams[a.Name] = w
		return w, nil
	}, nil); e != nil {
		t.Fatal(e)
	}
	if len(zstreams) != 2 || zstreams["large"].Len() != 21 || zstreams["empty"].Len() != 0 {
		t.Fatalf("7z streams: %+v", zstreams)
	}
	// ISO: stream entries through the same adapter and check exact content.
	isoPath := filepath.Join(dir, "sample.iso")
	if e = os.WriteFile(isoPath, buildTestISO(t, "rr", []isoTestFile{{"sub/inner.txt", "nested iso payload"}}), 0600); e != nil {
		t.Fatal(e)
	}
	ir, e := NewExternalReader(isoPath)
	if e != nil || ir.Kind != archiveISO || ir.FormatName != "iso" {
		t.Fatalf("iso reader: %+v %v", ir, e)
	}
	istreams := map[string]*captureStream{}
	if e = ir.ReadAll(context.Background(), func(a archiveEntry) (io.WriteCloser, error) {
		w := &captureStream{}
		istreams[a.Name] = w
		return w, nil
	}, nil); e != nil {
		t.Fatal(e)
	}
	if istreams["sub/inner.txt"] == nil || istreams["sub/inner.txt"].String() != "nested iso payload" {
		t.Fatalf("iso streams: %+v", istreams)
	}
}

func TestOpenExternalReaderBytes(t *testing.T) {
	tarData := buildTarBytes(t, []tarTestEntry{{name: "inner.txt", data: "bytes container payload"}})
	tr, e := OpenExternalReaderBytes(gzipBytes(t, tarData), "inner.tar.gz")
	if e != nil {
		t.Fatal(e)
	}
	if tr.FormatName != "gzip" {
		t.Fatalf("format=%q", tr.FormatName)
	}
	root := tr.root
	var got captureStream
	if e = tr.ReadAll(context.Background(), func(a archiveEntry) (io.WriteCloser, error) {
		if a.Name != "inner.txt" {
			t.Fatalf("entry name=%q", a.Name)
		}
		return &got, nil
	}, nil); e != nil {
		t.Fatal(e)
	}
	if got.String() != "bytes container payload" {
		t.Fatalf("content=%q", got.String())
	}
	if e = tr.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(root); !os.IsNotExist(e) {
		t.Fatalf("temp root still exists after Close: %v", e)
	}
	// A single compressed stream keeps the original base name without suffix.
	sr, e := OpenExternalReaderBytes(gzipBytes(t, []byte("single bytes stream")), "notes.txt.gz")
	if e != nil {
		t.Fatal(e)
	}
	entries, e := sr.List(context.Background())
	if e != nil || len(entries) != 1 || entries[0].Name != "notes.txt" {
		t.Fatalf("single stream list: %+v %v", entries, e)
	}
	rc, e := sr.OpenEntry(context.Background(), "notes.txt")
	if e != nil {
		t.Fatal(e)
	}
	b, e := io.ReadAll(rc)
	rc.Close()
	sr.Close()
	if e != nil || string(b) != "single bytes stream" {
		t.Fatalf("single stream content: %q %v", b, e)
	}
	// ISO magic is detected at offset 32769 even when the name has no .iso suffix.
	isoData := buildTestISO(t, "rr", []isoTestFile{{"a.txt", "iso bytes payload"}})
	ir, e := OpenExternalReaderBytes(isoData, "disk.bin")
	if e != nil || ir.FormatName != "iso" {
		t.Fatalf("iso bytes reader: %+v %v", ir, e)
	}
	var isoGot captureStream
	if e = ir.ReadAll(context.Background(), func(a archiveEntry) (io.WriteCloser, error) { return &isoGot, nil }, nil); e != nil {
		t.Fatal(e)
	}
	ir.Close()
	if isoGot.String() != "iso bytes payload" {
		t.Fatalf("iso bytes content=%q", isoGot.String())
	}
	if _, e = OpenExternalReaderBytes(nil, "x.bin"); e == nil {
		t.Fatal("empty payload accepted")
	}
	if _, e = OpenExternalReaderBytes([]byte("plain bytes, not a container"), "x.bin"); e == nil {
		t.Fatal("plain bytes accepted as external container")
	}
}

func TestExternalReaderSingleStreamAndRejectsOtherFormats(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "note.txt.gz")
	payload := []byte("single compressed stream payload")
	if e := os.WriteFile(p, gzipBytes(t, payload), 0600); e != nil {
		t.Fatal(e)
	}
	r, e := NewExternalReader(p)
	if e != nil {
		t.Fatal(e)
	}
	entries, e := r.List(context.Background())
	if e != nil || len(entries) != 1 || entries[0].Name != "note.txt" || entries[0].SizeKnown {
		t.Fatalf("single stream list: %+v %v", entries, e)
	}
	got, e := r.OpenEntry(context.Background(), "note.txt")
	if e != nil {
		t.Fatal(e)
	}
	b, e := io.ReadAll(got)
	got.Close()
	if e != nil || !bytes.Equal(b, payload) {
		t.Fatalf("single stream content: %q %v", b, e)
	}
	// Non-external formats and plain files are rejected by NewExternalReader.
	plain := filepath.Join(dir, "plain.txt")
	os.WriteFile(plain, []byte("not an archive"), 0600)
	if _, e = NewExternalReader(plain); e == nil {
		t.Fatal("plain file accepted as external reader")
	}
	src := filepath.Join(dir, "f.txt")
	os.WriteFile(src, []byte("x"), 0600)
	fp := filepath.Join(dir, "container.faw")
	if e = pack(context.Background(), []string{src}, fp, "faw3", 1, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = NewExternalReader(fp); e == nil {
		t.Fatal("FAW archive accepted by external reader")
	}
}
