package zip_test

import (
	stdzip "archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"engine/v2/internal/zip"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func putU16(b []byte, off int, v uint16) { binary.LittleEndian.PutUint16(b[off:], v) }
func putU32(b []byte, off int, v uint32) { binary.LittleEndian.PutUint32(b[off:], v) }
func getU16(b []byte, off int) uint16    { return binary.LittleEndian.Uint16(b[off:]) }
func getU32(b []byte, off int) uint32    { return binary.LittleEndian.Uint32(b[off:]) }

func cloneBytes(b []byte) []byte { return append([]byte(nil), b...) }

func findSig(t *testing.T, b []byte, sig string, last bool) int {
	t.Helper()
	var i int
	if last {
		i = bytes.LastIndex(b, []byte(sig))
	} else {
		i = bytes.Index(b, []byte(sig))
	}
	if i < 0 {
		t.Fatalf("signature %q not found", sig)
	}
	return i
}

// tinyZip builds a one-entry archive with our writer.
func tinyZip(t *testing.T, name string, method uint16, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.Add(name, data, method, time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.Bytes()
}

// rawStoreArchive hand-builds a single stored entry with arbitrary raw name
// bytes and general purpose flags (no UTF-8 assumptions by the builder).
func rawStoreArchive(nameBytes []byte, flags uint16, data []byte) []byte {
	var buf bytes.Buffer
	crc := crc32IEEE(data)
	localOff := uint32(buf.Len())
	var lh [30]byte
	putU32(lh[:], 0, 0x04034b50)
	putU16(lh[:], 4, 20)
	putU16(lh[:], 6, flags)
	putU16(lh[:], 8, zip.Store)
	putU16(lh[:], 10, 0)
	putU16(lh[:], 12, 0x21) // 1980-01-01
	putU32(lh[:], 14, crc)
	putU32(lh[:], 18, uint32(len(data)))
	putU32(lh[:], 22, uint32(len(data)))
	putU16(lh[:], 26, uint16(len(nameBytes)))
	putU16(lh[:], 28, 0)
	buf.Write(lh[:])
	buf.Write(nameBytes)
	buf.Write(data)

	cdStart := uint32(buf.Len())
	var ch [46]byte
	putU32(ch[:], 0, 0x02014b50)
	putU16(ch[:], 4, 20)
	putU16(ch[:], 6, 20)
	putU16(ch[:], 8, flags)
	putU16(ch[:], 10, zip.Store)
	putU16(ch[:], 12, 0)
	putU16(ch[:], 14, 0x21)
	putU32(ch[:], 16, crc)
	putU32(ch[:], 20, uint32(len(data)))
	putU32(ch[:], 24, uint32(len(data)))
	putU16(ch[:], 28, uint16(len(nameBytes)))
	putU32(ch[:], 42, localOff)
	buf.Write(ch[:])
	buf.Write(nameBytes)
	cdSize := uint32(buf.Len()) - cdStart
	var eocd [22]byte
	putU32(eocd[:], 0, 0x06054b50)
	putU16(eocd[:], 8, 1)
	putU16(eocd[:], 10, 1)
	putU32(eocd[:], 12, cdSize)
	putU32(eocd[:], 16, cdStart)
	buf.Write(eocd[:])
	return buf.Bytes()
}

func crc32IEEE(data []byte) uint32 {
	// CRC-32/IEEE via stdlib-independent bit loop; only used to build test fixtures.
	crc := ^uint32(0)
	for _, b := range data {
		crc ^= uint32(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xedb88320
			} else {
				crc >>= 1
			}
		}
	}
	return ^crc
}

type wantEntry struct {
	name     string
	method   uint16
	modified time.Time
	isDir    bool
	data     []byte
}

func buildStdlibArchive(t *testing.T, comment string, entries []wantEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := stdzip.NewWriter(&buf)
	for _, e := range entries {
		h := &stdzip.FileHeader{
			Name:     e.name,
			Method:   e.method,
			Modified: e.modified,
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatalf("CreateHeader(%q): %v", e.name, err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatalf("write %q: %v", e.name, err)
		}
	}
	if comment != "" {
		if err := zw.SetComment(comment); err != nil {
			t.Fatalf("SetComment: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("stdlib Close: %v", err)
	}
	return buf.Bytes()
}

func stdlibEntries() []wantEntry {
	pattern := make([]byte, 150000)
	for i := range pattern {
		pattern[i] = byte(i*31 + i/251)
	}
	raw := make([]byte, 256)
	for i := range raw {
		raw[i] = byte(i)
	}
	modified := func(y int, mo time.Month, d, h, mi, s int) time.Time {
		return time.Date(y, mo, d, h, mi, s, 0, time.UTC)
	}
	return []wantEntry{
		{name: "hello.txt", method: zip.Deflate, modified: modified(2024, 3, 15, 10, 30, 42),
			data: bytes.Repeat([]byte("Hello, ZIP world!\n"), 50)},
		{name: "empty.txt", method: zip.Deflate, modified: modified(2020, 1, 2, 3, 4, 6)},
		{name: "docs/", method: zip.Store, modified: modified(2022, 7, 8, 9, 10, 12), isDir: true},
		{name: "docs/readme.md", method: zip.Deflate, modified: modified(2022, 7, 8, 9, 10, 14),
			data: []byte("# readme\ncontents of a nested file\n")},
		{name: "raw.bin", method: zip.Store, modified: modified(2019, 11, 30, 23, 59, 58), data: raw},
		{name: "данные/файл.txt", method: zip.Deflate, modified: modified(2024, 2, 29, 0, 0, 0),
			data: []byte("кириллица в имени и данных")},
		{name: "big.txt", method: zip.Deflate, modified: modified(2024, 12, 31, 18, 45, 30), data: pattern},
		{name: "empty-store.txt", method: zip.Store, modified: modified(2001, 1, 1, 0, 0, 0)},
	}
}

// ---------------------------------------------------------------------------
// Stdlib parity: our reader on stdlib archives
// ---------------------------------------------------------------------------

func TestReaderParityWithStdlib(t *testing.T) {
	const comment = "archive comment: plain text, UTF-8 допустим"
	want := stdlibEntries()
	data := buildStdlibArchive(t, comment, want)

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	if zr.Comment != comment {
		t.Fatalf("Comment = %q, want %q", zr.Comment, comment)
	}
	if len(zr.Files) != len(want) {
		t.Fatalf("Files = %d, want %d", len(zr.Files), len(want))
	}

	szr, err := stdzip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("stdlib NewReader: %v", err)
	}
	if szr.Comment != comment {
		t.Fatalf("stdlib Comment = %q", szr.Comment)
	}

	for i, w := range want {
		f := zr.Files[i]
		sf := szr.File[i]
		if f.Name != w.name {
			t.Errorf("[%d] Name = %q, want %q", i, f.Name, w.name)
		}
		if f.RawName != f.Name {
			t.Errorf("[%d] RawName = %q, Name = %q", i, f.RawName, f.Name)
		}
		if f.Name != sf.Name {
			t.Errorf("[%d] Name = %q, stdlib %q", i, f.Name, sf.Name)
		}
		if f.Method != w.method || f.Method != sf.Method {
			t.Errorf("[%d] Method = %d, want %d (stdlib %d)", i, f.Method, w.method, sf.Method)
		}
		if f.IsDir != w.isDir || f.IsDir != sf.FileInfo().IsDir() {
			t.Errorf("[%d] IsDir = %v, want %v (stdlib %v)", i, f.IsDir, w.isDir, sf.FileInfo().IsDir())
		}
		if f.Encrypted || f.Unsupported {
			t.Errorf("[%d] unexpected Encrypted=%v Unsupported=%v", i, f.Encrypted, f.Unsupported)
		}
		if f.CRC32 != sf.CRC32 {
			t.Errorf("[%d] CRC32 = %08x, stdlib %08x", i, f.CRC32, sf.CRC32)
		}
		if f.CompressedSize != sf.CompressedSize64 {
			t.Errorf("[%d] CompressedSize = %d, stdlib %d", i, f.CompressedSize, sf.CompressedSize64)
		}
		if f.UncompressedSize != uint64(len(w.data)) || f.UncompressedSize != sf.UncompressedSize64 {
			t.Errorf("[%d] UncompressedSize = %d, want %d (stdlib %d)", i, f.UncompressedSize, len(w.data), sf.UncompressedSize64)
		}
		if !f.Modified.Equal(w.modified) || !f.Modified.Equal(sf.Modified) {
			t.Errorf("[%d] Modified = %v, want %v (stdlib %v)", i, f.Modified, w.modified, sf.Modified)
		}
		rc, err := f.Open()
		if err != nil {
			t.Errorf("[%d] Open: %v", i, err)
			continue
		}
		got, err := io.ReadAll(rc)
		if err != nil {
			t.Errorf("[%d] ReadAll: %v", i, err)
		}
		if cerr := rc.Close(); cerr != nil {
			t.Errorf("[%d] Close: %v", i, cerr)
		}
		if !bytes.Equal(got, w.data) {
			t.Errorf("[%d] data mismatch: got %d bytes, want %d", i, len(got), len(w.data))
		}
		// Reopen must work and give the same data.
		rc2, err := f.Open()
		if err != nil {
			t.Errorf("[%d] second Open: %v", i, err)
			continue
		}
		got2, err := io.ReadAll(rc2)
		rc2.Close()
		if err != nil || !bytes.Equal(got2, w.data) {
			t.Errorf("[%d] second read: err=%v, equal=%v", i, err, bytes.Equal(got2, w.data))
		}
	}
}

func TestStdlibDataDescriptors(t *testing.T) {
	// Stdlib CreateHeader on non-store entries writes a data descriptor
	// (flag bit 3) with zero local sizes; verify our reader handles it.
	want := []wantEntry{
		{name: "deflate.bin", method: zip.Deflate, modified: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			data: bytes.Repeat([]byte("descriptor data "), 4096)},
	}
	data := buildStdlibArchive(t, "", want)
	zr, err := zip.OpenBytes(data)
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	if len(zr.Files) != 1 {
		t.Fatalf("Files = %d", len(zr.Files))
	}
	f := zr.Files[0]
	if f.Flags&0x8 == 0 {
		t.Fatalf("expected data descriptor flag bit 3, flags = %#x", f.Flags)
	}
	rc, err := f.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, want[0].data) {
		t.Fatalf("data mismatch")
	}
}

func TestCommentWithSignatureBytes(t *testing.T) {
	// A comment containing the EOCD signature bytes must not confuse the
	// directory search (stdlib archive/zip itself trips over this input).
	comment := "note: PK\x05\x06 appears inside this comment; more trailing text to exceed a header"
	want := stdlibEntries()[:3]
	data := buildStdlibArchive(t, comment, want)
	zr, err := zip.OpenBytes(data)
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	if zr.Comment != comment {
		t.Fatalf("Comment = %q, want %q", zr.Comment, comment)
	}
	if len(zr.Files) != len(want) {
		t.Fatalf("Files = %d, want %d", len(zr.Files), len(want))
	}
	for i, w := range want {
		rc, err := zr.Files[i].Open()
		if err != nil {
			t.Fatalf("Open %d: %v", i, err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || !bytes.Equal(got, w.data) {
			t.Fatalf("entry %d read: err=%v", i, err)
		}
	}
}

// ---------------------------------------------------------------------------
// Writer: readable by stdlib and by ourselves
// ---------------------------------------------------------------------------

func TestWriterReadableByStdlibAndSelf(t *testing.T) {
	t1 := time.Date(2023, 12, 31, 23, 59, 58, 0, time.UTC)
	t2 := time.Date(2021, 6, 5, 4, 3, 2, 0, time.UTC)
	t3 := time.Date(2010, 2, 14, 15, 16, 18, 0, time.UTC)
	t4 := time.Date(2025, 1, 2, 3, 4, 6, 0, time.UTC)

	bin := make([]byte, 4096)
	for i := range bin {
		bin[i] = byte(i * 7)
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.Add("hello.txt", bytes.Repeat([]byte("hello zip "), 100), zip.Deflate, t1); err != nil {
		t.Fatalf("Add hello: %v", err)
	}
	if err := w.Add("raw/bytes.bin", bin, zip.Store, t2); err != nil {
		t.Fatalf("Add raw: %v", err)
	}
	if err := w.Add("empty.txt", nil, zip.Deflate, t3); err != nil {
		t.Fatalf("Add empty deflate: %v", err)
	}
	if err := w.Add("emptystore.txt", nil, zip.Store, time.Time{}); err != nil {
		t.Fatalf("Add empty store: %v", err)
	}
	if err := w.Add("dir/", nil, zip.Store, t4); err != nil {
		t.Fatalf("Add dir: %v", err)
	}
	if err := w.Add("папка/файл.txt", []byte("utf8 name content"), zip.Deflate, t1); err != nil {
		t.Fatalf("Add unicode: %v", err)
	}
	if err := w.AddEntry(zip.Entry{Name: `win\path.txt`, Method: zip.Store, Modified: t2, Data: []byte("backslash")}); err != nil {
		t.Fatalf("AddEntry: %v", err)
	}
	// Streaming Create with several writes.
	fw, err := w.Create("stream.txt", zip.Deflate, t1)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	for i := 0; i < 10; i++ {
		if _, err := fw.Write([]byte(fmt.Sprintf("chunk-%d;", i))); err != nil {
			t.Fatalf("FileWriter.Write: %v", err)
		}
	}
	if err := fw.Close(); err != nil {
		t.Fatalf("FileWriter.Close: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Writer.Close: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("second Writer.Close: %v", err)
	}

	type exp struct {
		name     string
		method   uint16
		modified time.Time
		zeroTime bool
		isDir    bool
		data     []byte
	}
	streamData := []byte("chunk-0;chunk-1;chunk-2;chunk-3;chunk-4;chunk-5;chunk-6;chunk-7;chunk-8;chunk-9;")
	expected := []exp{
		{name: "hello.txt", method: zip.Deflate, modified: t1, data: bytes.Repeat([]byte("hello zip "), 100)},
		{name: "raw/bytes.bin", method: zip.Store, modified: t2, data: bin},
		{name: "empty.txt", method: zip.Deflate, modified: t3},
		{name: "emptystore.txt", method: zip.Store, zeroTime: true},
		{name: "dir/", method: zip.Store, modified: t4, isDir: true},
		{name: "папка/файл.txt", method: zip.Deflate, modified: t1, data: []byte("utf8 name content")},
		{name: "win/path.txt", method: zip.Store, modified: t2, data: []byte("backslash")},
		{name: "stream.txt", method: zip.Deflate, modified: t1, data: streamData},
	}
	data := buf.Bytes()

	// Our reader.
	zr, err := zip.OpenBytes(data)
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	if len(zr.Files) != len(expected) {
		t.Fatalf("Files = %d, want %d", len(zr.Files), len(expected))
	}
	for i, e := range expected {
		f := zr.Files[i]
		if f.Name != e.name {
			t.Errorf("[%d] Name = %q, want %q", i, f.Name, e.name)
		}
		if f.Method != e.method {
			t.Errorf("[%d] Method = %d, want %d", i, f.Method, e.method)
		}
		if f.Flags&0x8 == 0 {
			t.Errorf("[%d] Flags = %#x, want data descriptor bit 3", i, f.Flags)
		}
		if f.Flags&0x800 == 0 {
			t.Errorf("[%d] Flags = %#x, want UTF-8 bit 11", i, f.Flags)
		}
		if f.IsDir != e.isDir {
			t.Errorf("[%d] IsDir = %v, want %v", i, f.IsDir, e.isDir)
		}
		if e.zeroTime {
			if !f.Modified.IsZero() {
				t.Errorf("[%d] Modified = %v, want zero", i, f.Modified)
			}
		} else if !f.Modified.Equal(e.modified) {
			t.Errorf("[%d] Modified = %v, want %v", i, f.Modified, e.modified)
		}
		rc, err := f.Open()
		if err != nil {
			t.Errorf("[%d] Open: %v", i, err)
			continue
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Errorf("[%d] ReadAll: %v", i, err)
		}
		if !bytes.Equal(got, e.data) {
			t.Errorf("[%d] data mismatch (%d vs %d bytes)", i, len(got), len(e.data))
		}
	}

	// Stdlib reader.
	szr, err := stdzip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("stdlib NewReader: %v", err)
	}
	if len(szr.File) != len(expected) {
		t.Fatalf("stdlib File = %d, want %d", len(szr.File), len(expected))
	}
	for i, e := range expected {
		sf := szr.File[i]
		if sf.Name != e.name {
			t.Errorf("stdlib [%d] Name = %q, want %q", i, sf.Name, e.name)
		}
		if sf.Method != e.method {
			t.Errorf("stdlib [%d] Method = %d, want %d", i, sf.Method, e.method)
		}
		if sf.FileInfo().IsDir() != e.isDir {
			t.Errorf("stdlib [%d] IsDir = %v, want %v", i, sf.FileInfo().IsDir(), e.isDir)
		}
		if !e.zeroTime && !sf.Modified.Equal(e.modified) {
			t.Errorf("stdlib [%d] Modified = %v, want %v", i, sf.Modified, e.modified)
		}
		rc, err := sf.Open()
		if err != nil {
			t.Errorf("stdlib [%d] Open: %v", i, err)
			continue
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Errorf("stdlib [%d] ReadAll: %v", i, err)
		}
		if !bytes.Equal(got, e.data) {
			t.Errorf("stdlib [%d] data mismatch (%d vs %d bytes)", i, len(got), len(e.data))
		}
		if sf.CRC32 != crc32IEEE(e.data) {
			t.Errorf("stdlib [%d] CRC32 = %08x, want %08x", i, sf.CRC32, crc32IEEE(e.data))
		}
	}
}

func TestEmptyArchive(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data := buf.Bytes()
	if len(data) != 22 {
		t.Fatalf("empty archive is %d bytes, want 22", len(data))
	}
	zr, err := zip.OpenBytes(data)
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	if len(zr.Files) != 0 || zr.Comment != "" {
		t.Fatalf("unexpected empty archive contents: %d files, comment %q", len(zr.Files), zr.Comment)
	}
	szr, err := stdzip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("stdlib NewReader: %v", err)
	}
	if len(szr.File) != 0 {
		t.Fatalf("stdlib File = %d, want 0", len(szr.File))
	}
}

func TestWriterErrors(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)

	if _, err := w.Create("a.txt", 12, time.Time{}); !errors.Is(err, zip.ErrUnsupported) {
		t.Errorf("Create bad method: got %v, want ErrUnsupported", err)
	}
	for _, bad := range []string{"", "a\x00b", strings.Repeat("x", 0x10000)} {
		if _, err := w.Create(bad, zip.Store, time.Time{}); !errors.Is(err, zip.ErrInvalidName) {
			t.Errorf("Create(%q): got %v, want ErrInvalidName", bad[:min(len(bad), 16)], err)
		}
	}
	fw, err := w.Create("a.txt", zip.Store, time.Time{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := w.Create("b.txt", zip.Store, time.Time{}); !errors.Is(err, zip.ErrEntryOpen) {
		t.Errorf("Create with open entry: got %v, want ErrEntryOpen", err)
	}
	if err := w.Close(); !errors.Is(err, zip.ErrEntryOpen) {
		t.Errorf("Close with open entry: got %v, want ErrEntryOpen", err)
	}
	if _, err := fw.Write([]byte("data")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := fw.Close(); err != nil {
		t.Fatalf("FileWriter.Close: %v", err)
	}
	if _, err := fw.Write([]byte("more")); !errors.Is(err, zip.ErrClosed) {
		t.Errorf("Write after Close: got %v, want ErrClosed", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Writer.Close: %v", err)
	}
	if err := fw.Close(); err != nil {
		t.Errorf("second FileWriter.Close: got %v, want nil", err)
	}
	if _, err := w.Create("c.txt", zip.Store, time.Time{}); !errors.Is(err, zip.ErrClosed) {
		t.Errorf("Create after Close: got %v, want ErrClosed", err)
	}
	if err := w.Add("c.txt", []byte("x"), zip.Store, time.Time{}); !errors.Is(err, zip.ErrClosed) {
		t.Errorf("Add after Close: got %v, want ErrClosed", err)
	}

	// Underlying write failure must surface and stick.
	fail := &failWriter{limit: 20}
	w2 := zip.NewWriter(fail)
	if err := w2.Add("a.txt", bytes.Repeat([]byte("x"), 100), zip.Deflate, time.Time{}); err == nil {
		t.Errorf("Add with failing writer: expected error")
	}
	if err := w2.Close(); err == nil {
		t.Errorf("Close with failing writer: expected error")
	}
}

type failWriter struct {
	limit int
	n     int
}

func (f *failWriter) Write(p []byte) (int, error) {
	if f.n >= f.limit {
		return 0, errors.New("disk full")
	}
	if f.n+len(p) > f.limit {
		m := f.limit - f.n
		f.n = f.limit
		return m, errors.New("disk full")
	}
	f.n += len(p)
	return len(p), nil
}

func TestWriterBackslashNormalized(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.Add(`a\b\c.txt`, []byte("x"), zip.Store, time.Time{}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	zr, err := zip.OpenBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	if zr.Files[0].Name != "a/b/c.txt" {
		t.Fatalf("Name = %q, want a/b/c.txt", zr.Files[0].Name)
	}
}

// ---------------------------------------------------------------------------
// Zip64 via writer options, prefixes, trailing data
// ---------------------------------------------------------------------------

func TestZip64ForcedAndPrepend(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriterOptions(&buf, zip.WriterOptions{ForceZip64: true})
	if err := w.Add("a.txt", []byte("alpha"), zip.Store, time.Time{}); err != nil {
		t.Fatalf("Add a: %v", err)
	}
	if err := w.Add("b/b.txt", bytes.Repeat([]byte("zip64-"), 500), zip.Deflate, time.Time{}); err != nil {
		t.Fatalf("Add b: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data := buf.Bytes()

	// The classic EOCD must carry sentinels, and a Zip64 EOCD + locator must exist.
	eocd := findSig(t, data, "PK\x05\x06", true)
	if getU16(data, eocd+8) != 0xffff || getU16(data, eocd+10) != 0xffff ||
		getU32(data, eocd+12) != 0xffffffff || getU32(data, eocd+16) != 0xffffffff {
		t.Fatalf("classic EOCD fields are not saturated: % x", data[eocd:eocd+22])
	}
	if findSig(t, data, "PK\x06\x06", true) < 0 || findSig(t, data, "PK\x06\x07", true) < 0 {
		t.Fatalf("missing zip64 EOCD record or locator")
	}

	check := func(t *testing.T, archive []byte) {
		t.Helper()
		zr, err := zip.OpenBytes(archive)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		if len(zr.Files) != 2 {
			t.Fatalf("Files = %d, want 2", len(zr.Files))
		}
		wantData := [][]byte{[]byte("alpha"), bytes.Repeat([]byte("zip64-"), 500)}
		for i, f := range zr.Files {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("Open %d: %v", i, err)
			}
			got, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatalf("ReadAll %d: %v", i, err)
			}
			if !bytes.Equal(got, wantData[i]) {
				t.Fatalf("entry %d data mismatch", i)
			}
		}
	}

	check(t, data)

	// Stdlib must read our forced-Zip64 archive too.
	szr, err := stdzip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("stdlib NewReader: %v", err)
	}
	if len(szr.File) != 2 || szr.File[0].Name != "a.txt" || szr.File[1].Name != "b/b.txt" {
		t.Fatalf("stdlib entries unexpected: %d", len(szr.File))
	}

	// Prepended data (self-extracting stub) with and without Zip64.
	prefix := []byte("MZ\x90\x00 fake self-extracting stub with some padding bytes")
	prefixed := append(cloneBytes(prefix), data...)
	check(t, prefixed)

	plain := tinyZip(t, "p.txt", zip.Deflate, []byte("plain payload"))
	prefixedPlain := append(cloneBytes(prefix), plain...)
	zr, err := zip.OpenBytes(prefixedPlain)
	if err != nil {
		t.Fatalf("OpenBytes prefixed plain: %v", err)
	}
	rc, err := zr.Files[0].Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || string(got) != "plain payload" {
		t.Fatalf("prefixed plain read: %q, %v", got, err)
	}

	// Trailing garbage after the EOCD: tolerated via the fallback candidate.
	withTrailing := append(cloneBytes(data), []byte("TRAILING-JUNK")...)
	check(t, withTrailing)
}

func TestWriterZip64ManyEntries(t *testing.T) {
	const n = 65536
	var buf bytes.Buffer
	buf.Grow(n * 96)
	w := zip.NewWriter(&buf)
	for i := 0; i < n; i++ {
		if err := w.Add("f", nil, zip.Store, time.Time{}); err != nil {
			t.Fatalf("Add %d: %v", i, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data := buf.Bytes()
	eocd := findSig(t, data, "PK\x05\x06", true)
	if getU16(data, eocd+10) != 0xffff || getU32(data, eocd+16) != 0xffffffff {
		t.Fatalf("expected saturated Zip64 EOCD for %d entries", n)
	}

	zr, err := zip.OpenBytes(data)
	if err != nil {
		t.Fatalf("OpenBytes: %v", err)
	}
	if len(zr.Files) != n {
		t.Fatalf("Files = %d, want %d", len(zr.Files), n)
	}
	for _, idx := range []int{0, 1, n / 2, n - 2, n - 1} {
		f := zr.Files[idx]
		if f.Name != "f" || f.UncompressedSize != 0 || f.CompressedSize != 0 || !f.IsDir && f.Method != zip.Store {
			t.Fatalf("entry %d unexpected: %+v", idx, f)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("Open %d: %v", idx, err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || len(got) != 0 {
			t.Fatalf("entry %d read: len=%d err=%v", idx, len(got), err)
		}
	}

	// MaxEntries limit still applies to Zip64 archives.
	if _, err := zip.OpenBytesOptions(data, zip.Options{MaxEntries: n - 1}); !errors.Is(err, zip.ErrTooManyEntries) {
		t.Fatalf("MaxEntries: got %v, want ErrTooManyEntries", err)
	}

	// Cross-check with stdlib reader.
	szr, err := stdzip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("stdlib NewReader: %v", err)
	}
	if len(szr.File) != n {
		t.Fatalf("stdlib File = %d, want %d", len(szr.File), n)
	}
}

// ---------------------------------------------------------------------------
// Resource limits and zip bombs
// ---------------------------------------------------------------------------

func TestOptionsLimits(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.Add("a.txt", bytes.Repeat([]byte("a"), 1000), zip.Deflate, time.Time{}); err != nil {
		t.Fatalf("Add a: %v", err)
	}
	if err := w.Add("bb/cc.bin", bytes.Repeat([]byte{7}, 2000), zip.Store, time.Time{}); err != nil {
		t.Fatalf("Add cc: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data := buf.Bytes()

	okOpts := zip.Options{MaxEntries: 2, MaxTotalSize: 3000, MaxEntrySize: 2000, MaxNameLen: 9, MaxCompressionRatio: 100000}
	zr, err := zip.OpenBytesOptions(data, okOpts)
	if err != nil {
		t.Fatalf("exact-limit options: %v", err)
	}
	if len(zr.Files) != 2 {
		t.Fatalf("Files = %d", len(zr.Files))
	}

	cases := []struct {
		name string
		opts zip.Options
		want error
	}{
		{"MaxEntries", zip.Options{MaxEntries: 1}, zip.ErrTooManyEntries},
		{"MaxEntrySize", zip.Options{MaxEntrySize: 1999}, zip.ErrEntryTooLarge},
		{"MaxTotalSize", zip.Options{MaxTotalSize: 2999}, zip.ErrTotalTooLarge},
		{"MaxNameLen", zip.Options{MaxNameLen: 8}, zip.ErrNameTooLong},
		{"MaxCompressionRatio", zip.Options{MaxCompressionRatio: 5}, zip.ErrCompressionRatio},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := zip.OpenBytesOptions(data, tc.opts)
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}

	// Ratio limit 1 accepts stored entries whose size equals compressed size.
	var storeBuf bytes.Buffer
	sw := zip.NewWriter(&storeBuf)
	if err := sw.Add("same.bin", bytes.Repeat([]byte{1}, 100), zip.Store, time.Time{}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	sw.Close()
	if _, err := zip.OpenBytesOptions(storeBuf.Bytes(), zip.Options{MaxCompressionRatio: 1}); err != nil {
		t.Fatalf("stored entry with ratio 1: %v", err)
	}

	// A crafted header claiming zero compressed bytes with nonzero
	// uncompressed bytes is rejected even with default options.
	crafted := tinyZip(t, "z.bin", zip.Store, bytes.Repeat([]byte{3}, 100))
	cd := findSig(t, crafted, "PK\x01\x02", false)
	putU32(crafted, cd+20, 0) // compressed size 0, uncompressed stays 100
	if _, err := zip.OpenBytes(crafted); !errors.Is(err, zip.ErrCompressionRatio) {
		t.Fatalf("zero compressed crafted header: got %v, want ErrCompressionRatio", err)
	}
}

func TestZipBombLimits(t *testing.T) {
	const bombSize = 8 << 20
	bomb := make([]byte, bombSize)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.Add("zeros.bin", bomb, zip.Deflate, time.Time{}); err != nil {
		t.Fatalf("Add bomb: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data := buf.Bytes()
	if len(data) > 64<<10 {
		t.Fatalf("bomb archive too large for test: %d bytes", len(data))
	}

	// Default options accept and read the entry.
	zr, err := zip.OpenBytes(data)
	if err != nil {
		t.Fatalf("OpenBytes default: %v", err)
	}
	f := zr.Files[0]
	if f.UncompressedSize != bombSize || f.CompressedSize == 0 {
		t.Fatalf("unexpected sizes: uncomp=%d comp=%d", f.UncompressedSize, f.CompressedSize)
	}
	t.Logf("%d zero bytes compressed to %d bytes (ratio %d:1)", bombSize, len(data), uint64(bombSize)/f.CompressedSize)
	if uint64(bombSize) <= 100*f.CompressedSize {
		t.Fatalf("ratio too small to test: %d -> %d", bombSize, f.CompressedSize)
	}
	rc, err := f.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	n, err := io.Copy(io.Discard, rc)
	rc.Close()
	if err != nil || n != bombSize {
		t.Fatalf("default read: n=%d err=%v", n, err)
	}

	// Ratio guard rejects at parse time.
	if _, err := zip.OpenBytesOptions(data, zip.Options{MaxCompressionRatio: 100}); !errors.Is(err, zip.ErrCompressionRatio) {
		t.Fatalf("ratio 100: got %v, want ErrCompressionRatio", err)
	}
	needRatio := (uint64(bombSize) + f.CompressedSize - 1) / f.CompressedSize
	if _, err := zip.OpenBytesOptions(data, zip.Options{MaxCompressionRatio: needRatio}); err != nil {
		t.Fatalf("ratio %d (ceiling) should be accepted: %v", needRatio, err)
	}
	if needRatio > 1 {
		if _, err := zip.OpenBytesOptions(data, zip.Options{MaxCompressionRatio: needRatio - 1}); !errors.Is(err, zip.ErrCompressionRatio) {
			t.Fatalf("ratio %d: got %v, want ErrCompressionRatio", needRatio-1, err)
		}
	}

	// Entry and total size guards reject at parse time.
	if _, err := zip.OpenBytesOptions(data, zip.Options{MaxEntrySize: 1 << 20}); !errors.Is(err, zip.ErrEntryTooLarge) {
		t.Fatalf("MaxEntrySize: got %v, want ErrEntryTooLarge", err)
	}
	if _, err := zip.OpenBytesOptions(data, zip.Options{MaxTotalSize: 1 << 20}); !errors.Is(err, zip.ErrTotalTooLarge) {
		t.Fatalf("MaxTotalSize: got %v, want ErrTotalTooLarge", err)
	}

	// Lying header: central directory claims 1 MiB for an 8 MiB stream.
	lying := cloneBytes(data)
	cd := findSig(t, lying, "PK\x01\x02", false)
	putU32(lying, cd+24, 1<<20)
	lzr, err := zip.OpenBytes(lying)
	if err != nil {
		t.Fatalf("OpenBytes lying: %v", err)
	}
	lrc, err := lzr.Files[0].Open()
	if err != nil {
		t.Fatalf("Open lying: %v", err)
	}
	n, err = io.Copy(io.Discard, lrc)
	lrc.Close()
	if !errors.Is(err, zip.ErrSizeMismatch) {
		t.Fatalf("lying size read: err = %v, want ErrSizeMismatch", err)
	}
	if n > 1<<20 {
		t.Fatalf("read %d bytes past declared 1 MiB", n)
	}

	// Lying header the other way: claims more than the stream produces.
	lying2 := cloneBytes(data)
	cd2 := findSig(t, lying2, "PK\x01\x02", false)
	putU32(lying2, cd2+24, bombSize+1000)
	lzr2, err := zip.OpenBytes(lying2)
	if err != nil {
		t.Fatalf("OpenBytes lying2: %v", err)
	}
	lrc2, err := lzr2.Files[0].Open()
	if err != nil {
		t.Fatalf("Open lying2: %v", err)
	}
	n, err = io.Copy(io.Discard, lrc2)
	lrc2.Close()
	if !errors.Is(err, zip.ErrSizeMismatch) {
		t.Fatalf("short stream read: err = %v, want ErrSizeMismatch", err)
	}
	if n != bombSize {
		t.Fatalf("read %d bytes, want %d", n, bombSize)
	}
}

// ---------------------------------------------------------------------------
// Synthetic corruption and flag handling
// ---------------------------------------------------------------------------

func TestEncryptedAndUnsupportedFlags(t *testing.T) {
	baseStore := tinyZip(t, "a.txt", zip.Store, []byte("hello world"))
	baseDeflate := tinyZip(t, "a.txt", zip.Deflate, bytes.Repeat([]byte("abc"), 100))

	t.Run("traditional encryption bit", func(t *testing.T) {
		b := cloneBytes(baseStore)
		cd := findSig(t, b, "PK\x01\x02", false)
		putU16(b, cd+8, getU16(b, cd+8)|0x1)
		putU16(b, 6, getU16(b, 6)|0x1)
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		f := zr.Files[0]
		if !f.Encrypted || f.Unsupported {
			t.Fatalf("Encrypted=%v Unsupported=%v, want true/false", f.Encrypted, f.Unsupported)
		}
		if _, err := f.Open(); !errors.Is(err, zip.ErrEncrypted) {
			t.Fatalf("Open: got %v, want ErrEncrypted", err)
		}
	})

	t.Run("strong encryption bit", func(t *testing.T) {
		b := cloneBytes(baseStore)
		cd := findSig(t, b, "PK\x01\x02", false)
		putU16(b, cd+8, getU16(b, cd+8)|0x40)
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		if !zr.Files[0].Encrypted {
			t.Fatalf("strong encryption flag not detected")
		}
		if _, err := zr.Files[0].Open(); !errors.Is(err, zip.ErrEncrypted) {
			t.Fatalf("Open: got %v, want ErrEncrypted", err)
		}
	})

	t.Run("AES method 99", func(t *testing.T) {
		b := cloneBytes(baseDeflate)
		cd := findSig(t, b, "PK\x01\x02", false)
		putU16(b, 8, 99)
		putU16(b, cd+10, 99)
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		f := zr.Files[0]
		if f.Method != 99 || !f.Encrypted || !f.Unsupported {
			t.Fatalf("Method=%d Encrypted=%v Unsupported=%v", f.Method, f.Encrypted, f.Unsupported)
		}
		if _, err := f.Open(); !errors.Is(err, zip.ErrEncrypted) {
			t.Fatalf("Open: got %v, want ErrEncrypted", err)
		}
	})

	t.Run("unsupported method", func(t *testing.T) {
		b := cloneBytes(baseDeflate)
		cd := findSig(t, b, "PK\x01\x02", false)
		putU16(b, 8, 12) // bzip2
		putU16(b, cd+10, 12)
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		f := zr.Files[0]
		if f.Method != 12 || f.Encrypted || !f.Unsupported {
			t.Fatalf("Method=%d Encrypted=%v Unsupported=%v", f.Method, f.Encrypted, f.Unsupported)
		}
		if _, err := f.Open(); !errors.Is(err, zip.ErrUnsupported) {
			t.Fatalf("Open: got %v, want ErrUnsupported", err)
		}
	})
}

func TestCorruptAndTruncated(t *testing.T) {
	store := tinyZip(t, "a.txt", zip.Store, []byte("hello world, stored data"))
	deflateData := bytes.Repeat([]byte("abc123"), 200)
	deflate := tinyZip(t, "a.txt", zip.Deflate, deflateData)

	t.Run("corrupt central CRC", func(t *testing.T) {
		b := cloneBytes(store)
		cd := findSig(t, b, "PK\x01\x02", false)
		putU32(b, cd+16, getU32(b, cd+16)^0xff)
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		rc, err := zr.Files[0].Open()
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		_, err = io.ReadAll(rc)
		rc.Close()
		if !errors.Is(err, zip.ErrChecksum) {
			t.Fatalf("ReadAll: got %v, want ErrChecksum", err)
		}
	})

	t.Run("corrupt stored data", func(t *testing.T) {
		b := cloneBytes(store)
		b[30+len("a.txt")] ^= 0xff
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		rc, err := zr.Files[0].Open()
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		_, err = io.ReadAll(rc)
		rc.Close()
		if !errors.Is(err, zip.ErrChecksum) {
			t.Fatalf("ReadAll: got %v, want ErrChecksum", err)
		}
	})

	t.Run("corrupt deflate data", func(t *testing.T) {
		b := cloneBytes(deflate)
		dataOff := 30 + len("a.txt")
		b[dataOff] = (b[dataOff] &^ 0x06) | 0x06 // reserved block type 3
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		rc, err := zr.Files[0].Open()
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		_, err = io.ReadAll(rc)
		rc.Close()
		if !errors.Is(err, zip.ErrFormat) {
			t.Fatalf("ReadAll: got %v, want ErrFormat", err)
		}
	})

	t.Run("truncated archives", func(t *testing.T) {
		for name, base := range map[string][]byte{"store": store, "deflate": deflate} {
			cuts := []int{0, 1, 4, 10, 21, 22, 29, 30, len(base) / 3, len(base) / 2, len(base) - 30, len(base) - 22, len(base) - 10, len(base) - 1}
			for _, cut := range cuts {
				if cut < 0 || cut >= len(base) {
					continue
				}
				zr, err := zip.OpenBytes(base[:cut])
				if err == nil {
					for _, f := range zr.Files {
						rc, oerr := f.Open()
						if oerr != nil {
							continue
						}
						io.Copy(io.Discard, io.LimitReader(rc, 1<<20))
						rc.Close()
					}
					t.Errorf("%s truncated to %d: OpenBytes unexpectedly succeeded", name, cut)
					continue
				}
				if !errors.Is(err, zip.ErrFormat) {
					t.Errorf("%s truncated to %d: error %v does not wrap ErrFormat", name, cut, err)
				}
			}
		}
	})

	t.Run("bad EOCD comment length", func(t *testing.T) {
		b := cloneBytes(store)
		eocd := findSig(t, b, "PK\x05\x06", true)
		putU16(b, eocd+20, 0xffff)
		if _, err := zip.OpenBytes(b); !errors.Is(err, zip.ErrFormat) {
			t.Fatalf("got %v, want ErrFormat", err)
		}
	})

	t.Run("zip64 markers without locator", func(t *testing.T) {
		b := cloneBytes(store)
		eocd := findSig(t, b, "PK\x05\x06", true)
		putU32(b, eocd+16, 0xffffffff)
		if _, err := zip.OpenBytes(b); !errors.Is(err, zip.ErrFormat) {
			t.Fatalf("got %v, want ErrFormat", err)
		}
	})

	t.Run("multi-disk", func(t *testing.T) {
		b := cloneBytes(store)
		eocd := findSig(t, b, "PK\x05\x06", true)
		putU16(b, eocd+4, 1)
		if _, err := zip.OpenBytes(b); !errors.Is(err, zip.ErrMultiDisk) {
			t.Fatalf("got %v, want ErrMultiDisk", err)
		}
	})

	t.Run("bad local signature", func(t *testing.T) {
		b := cloneBytes(store)
		b[0] ^= 0xff
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		if _, err := zr.Files[0].Open(); !errors.Is(err, zip.ErrFormat) {
			t.Fatalf("Open: got %v, want ErrFormat", err)
		}
	})

	t.Run("local method mismatch", func(t *testing.T) {
		b := cloneBytes(store)
		cd := findSig(t, b, "PK\x01\x02", false)
		putU16(b, cd+10, zip.Deflate) // central says deflate, local says store
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		if _, err := zr.Files[0].Open(); !errors.Is(err, zip.ErrFormat) {
			t.Fatalf("Open: got %v, want ErrFormat", err)
		}
	})

	t.Run("compressed data extends past end", func(t *testing.T) {
		b := cloneBytes(store)
		cd := findSig(t, b, "PK\x01\x02", false)
		putU32(b, cd+20, 0x7fffffff)
		zr, err := zip.OpenBytes(b)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		if _, err := zr.Files[0].Open(); !errors.Is(err, zip.ErrFormat) {
			t.Fatalf("Open: got %v, want ErrFormat", err)
		}
	})

	t.Run("lying sizes on deflate entry", func(t *testing.T) {
		smaller := cloneBytes(deflate)
		cd := findSig(t, smaller, "PK\x01\x02", false)
		putU32(smaller, cd+24, 500)
		zr, err := zip.OpenBytes(smaller)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		rc, err := zr.Files[0].Open()
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if !errors.Is(err, zip.ErrSizeMismatch) || len(got) != 500 {
			t.Fatalf("smaller: len=%d err=%v, want 500 bytes and ErrSizeMismatch", len(got), err)
		}

		bigger := cloneBytes(deflate)
		cd2 := findSig(t, bigger, "PK\x01\x02", false)
		putU32(bigger, cd2+24, uint32(len(deflateData)+1000))
		zr2, err := zip.OpenBytes(bigger)
		if err != nil {
			t.Fatalf("OpenBytes: %v", err)
		}
		rc2, err := zr2.Files[0].Open()
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		got2, err := io.ReadAll(rc2)
		rc2.Close()
		if !errors.Is(err, zip.ErrSizeMismatch) || len(got2) != len(deflateData) {
			t.Fatalf("bigger: len=%d err=%v, want %d bytes and ErrSizeMismatch", len(got2), err, len(deflateData))
		}
	})

	t.Run("not a zip", func(t *testing.T) {
		for _, b := range [][]byte{nil, {}, []byte("not a zip"), bytes.Repeat([]byte("PK\x05\x06"), 100)} {
			if _, err := zip.OpenBytes(b); !errors.Is(err, zip.ErrFormat) {
				t.Errorf("OpenBytes(%d bytes): got %v, want ErrFormat", len(b), err)
			}
		}
	})

	t.Run("negative size or nil reader", func(t *testing.T) {
		if _, err := zip.NewReader(bytes.NewReader(nil), -1); !errors.Is(err, zip.ErrFormat) {
			t.Errorf("negative size: got %v, want ErrFormat", err)
		}
		if _, err := zip.NewReader(nil, 0); !errors.Is(err, zip.ErrFormat) {
			t.Errorf("nil reader: got %v, want ErrFormat", err)
		}
	})
}

func TestNamesCP437AndUnicode(t *testing.T) {
	data := []byte("content")
	// No UTF-8 flag; bytes 0x82 and 0x9b are CP437 é and ¢.
	raw := rawStoreArchive([]byte{0x82, 'A', '/', 0x9b}, 0, data)
	zr, err := zip.OpenBytes(raw)
	if err != nil {
		t.Fatalf("OpenBytes cp437: %v", err)
	}
	f := zr.Files[0]
	if f.RawName != "éA/¢" || f.Name != "éA/¢" {
		t.Fatalf("cp437 name: RawName=%q Name=%q, want éA/¢", f.RawName, f.Name)
	}
	if f.IsDir || f.Method != zip.Store || f.CRC32 != crc32IEEE(data) {
		t.Fatalf("unexpected metadata: %+v", f)
	}
	rc, err := f.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("read: %q err=%v", got, err)
	}

	// UTF-8 flag with a backslash: RawName keeps it, Name normalizes it.
	raw2 := rawStoreArchive([]byte("папка\\файл.txt"), 0x800, data)
	zr2, err := zip.OpenBytes(raw2)
	if err != nil {
		t.Fatalf("OpenBytes utf8: %v", err)
	}
	f2 := zr2.Files[0]
	if f2.RawName != "папка\\файл.txt" || f2.Name != "папка/файл.txt" {
		t.Fatalf("utf8 name: RawName=%q Name=%q", f2.RawName, f2.Name)
	}
}

func TestSafePath(t *testing.T) {
	good := map[string]string{
		"a/b.txt":           "a/b.txt",
		`a\b.txt`:           "a/b.txt",
		"./a//b":            "a/b",
		"a/b/":              "a/b/",
		"...":               "...",
		"a/./b":             "a/b",
		"word/document.xml": "word/document.xml",
	}
	for in, want := range good {
		got, err := zip.SafePath(in)
		if err != nil || got != want {
			t.Errorf("SafePath(%q) = %q, %v; want %q, nil", in, got, err, want)
		}
	}
	bad := []string{"", ".", "..", "../a", "a/../b", "a/..", "/abs", `\abs`, `C:\x`, "C:foo", "a/b:c", "a/\x00b", "./"}
	for _, in := range bad {
		if got, err := zip.SafePath(in); !errors.Is(err, zip.ErrUnsafePath) {
			t.Errorf("SafePath(%q) = %q, %v; want ErrUnsafePath", in, got, err)
		}
	}
}

// ---------------------------------------------------------------------------
// File API
// ---------------------------------------------------------------------------

func TestOpenReaderFile(t *testing.T) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.Add("one.txt", []byte("first"), zip.Deflate, time.Time{}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := w.Add("two.txt", []byte("second"), zip.Store, time.Time{}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	path := filepath.Join(t.TempDir(), "test.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	rc, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	if len(rc.Files) != 2 {
		t.Fatalf("Files = %d, want 2", len(rc.Files))
	}
	f0 := rc.Files[0]
	r, err := f0.Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := io.ReadAll(r)
	r.Close()
	if err != nil || string(got) != "first" {
		t.Fatalf("read: %q, %v", got, err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := f0.Open(); !errors.Is(err, zip.ErrClosed) {
		t.Fatalf("Open after Close: got %v, want ErrClosed", err)
	}

	if _, err := zip.OpenReader(filepath.Join(t.TempDir(), "missing.zip")); err == nil {
		t.Errorf("OpenReader missing file: expected error")
	}
	if _, err := zip.OpenReader(t.TempDir()); err == nil {
		t.Errorf("OpenReader directory: expected error")
	}
	if _, err := zip.OpenReaderOptions(path, zip.Options{MaxEntries: 1}); !errors.Is(err, zip.ErrTooManyEntries) {
		t.Errorf("OpenReaderOptions MaxEntries: got %v, want ErrTooManyEntries", err)
	}
}

// ---------------------------------------------------------------------------
// Mutation robustness
// ---------------------------------------------------------------------------

func TestMutationRobustness(t *testing.T) {
	plain := tinyZip(t, "a.txt", zip.Deflate, bytes.Repeat([]byte("mutation "), 100))
	var zbuf bytes.Buffer
	w := zip.NewWriterOptions(&zbuf, zip.WriterOptions{ForceZip64: true})
	if err := w.Add("a.txt", []byte("alpha"), zip.Store, time.Time{}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := w.Add("b.txt", bytes.Repeat([]byte("bravo "), 50), zip.Deflate, time.Time{}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	zip64 := zbuf.Bytes()

	opts := zip.Options{MaxEntries: 1000, MaxEntrySize: 1 << 20, MaxTotalSize: 4 << 20, MaxCompressionRatio: 200}
	tryOpen := func(t *testing.T, data []byte) {
		t.Helper()
		zr, err := zip.OpenBytesOptions(data, opts)
		if err != nil {
			return
		}
		for _, f := range zr.Files {
			rc, err := f.Open()
			if err != nil {
				continue
			}
			io.Copy(io.Discard, io.LimitReader(rc, 1<<20))
			rc.Close()
		}
	}

	// Exhaustive single-byte mutations over the tail (central directory +
	// Zip64 records + EOCD) of both archives.
	for _, base := range map[string][]byte{"plain": plain, "zip64": zip64} {
		start := len(base) - 260
		if start < 0 {
			start = 0
		}
		for pos := start; pos < len(base); pos++ {
			for _, val := range []byte{0x00, 0xff, base[pos] ^ 0x01} {
				m := cloneBytes(base)
				m[pos] = val
				tryOpen(t, m)
			}
		}
	}

	// Deterministic random mutations: flips, overwrites, truncations.
	rng := rand.New(rand.NewSource(0x5eed))
	bases := [][]byte{plain, zip64, buildStdlibArchive(t, "comment", stdlibEntries()[:4])}
	for iter := 0; iter < 400; iter++ {
		base := bases[iter%len(bases)]
		m := cloneBytes(base)
		switch rng.Intn(3) {
		case 0: // bit flips
			n := 1 + rng.Intn(6)
			for i := 0; i < n; i++ {
				pos := rng.Intn(len(m))
				m[pos] ^= 1 << uint(rng.Intn(8))
			}
		case 1: // random byte overwrite
			n := 1 + rng.Intn(4)
			for i := 0; i < n; i++ {
				m[rng.Intn(len(m))] = byte(rng.Intn(256))
			}
		case 2: // truncate
			m = m[:rng.Intn(len(m))]
		}
		tryOpen(t, m)
	}
}

// ---------------------------------------------------------------------------
// Benchmarks
// ---------------------------------------------------------------------------

func benchArchive(b *testing.B, n int) []byte {
	b.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	payload := bytes.Repeat([]byte("benchmark payload 0123456789 "), 40)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("word/document%d.xml", i)
		if err := w.Add(name, payload, zip.Deflate, time.Time{}); err != nil {
			b.Fatalf("Add: %v", err)
		}
	}
	if err := w.Close(); err != nil {
		b.Fatalf("Close: %v", err)
	}
	return buf.Bytes()
}

func BenchmarkReaderOpen(b *testing.B) {
	data := benchArchive(b, 20)
	readerAt := bytes.NewReader(data)
	size := int64(len(data))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		zr, err := zip.NewReader(readerAt, size)
		if err != nil {
			b.Fatal(err)
		}
		if len(zr.Files) != 20 {
			b.Fatal("unexpected entry count")
		}
	}
}

func BenchmarkReadDeflateEntry(b *testing.B) {
	data := bytes.Repeat([]byte("The quick brown fox jumps over the lazy dog. "), 24000) // ~1 MiB
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	if err := w.Add("payload.txt", data, zip.Deflate, time.Time{}); err != nil {
		b.Fatalf("Add: %v", err)
	}
	if err := w.Close(); err != nil {
		b.Fatalf("Close: %v", err)
	}
	archive := buf.Bytes()
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		zr, err := zip.OpenBytes(archive)
		if err != nil {
			b.Fatal(err)
		}
		rc, err := zr.Files[0].Open()
		if err != nil {
			b.Fatal(err)
		}
		n, err := io.Copy(io.Discard, rc)
		rc.Close()
		if err != nil || n != int64(len(data)) {
			b.Fatalf("read: n=%d err=%v", n, err)
		}
	}
}
