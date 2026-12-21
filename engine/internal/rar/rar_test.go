package rar

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	noteText    = "Fawusk native RAR reader test.\nSecond line of plain text."
	readmeText  = "Subfolder entry: alpha 0.10 archive reader."
	file1Text   = "file1\n"
	file2Text   = "file2\n"
	longFnText  = "long fn\n"
	fileText    = "file\n"
	pwnedText   = "ZIPSLIP-VIA-SYMLINK-OK\n"
	uniDir      = "sub/üȵĩöḋè"
	rar5Fixture = int64(1797654842)
)

type archiveReader interface {
	Next() (*FileHeader, error)
	Read([]byte) (int, error)
	Close() error
}

type readEntry struct {
	hdr  FileHeader
	data []byte
	err  error
}

var testdataDir string

// TestMain decodes the base64 fixture files into a temporary directory so no
// raw RAR archives (or nested executables inside them) are stored in the
// source tree; tests see real archive files with their original names.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "rar-testdata-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	entries, err := os.ReadDir("testdata")
	if err != nil {
		os.RemoveAll(dir)
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".b64") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join("testdata", e.Name()))
		if err != nil {
			os.RemoveAll(dir)
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		clean := strings.Map(func(r rune) rune {
			if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, string(raw))
		dec, err := base64.StdEncoding.DecodeString(clean)
		if err != nil {
			os.RemoveAll(dir)
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Join(dir, strings.TrimSuffix(e.Name(), ".b64")), dec, 0644); err != nil {
			os.RemoveAll(dir)
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	testdataDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func testdata(name string) string {
	if testdataDir != "" {
		return filepath.Join(testdataDir, name)
	}
	return filepath.Join("testdata", name)
}

// readAllEntries reads every entry and its content; any header error fails the
// test, while content read errors are recorded per entry.
func readAllEntries(t *testing.T, ar archiveReader) []readEntry {
	t.Helper()
	var out []readEntry
	for {
		h, err := ar.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		data, rerr := io.ReadAll(ar)
		out = append(out, readEntry{hdr: *h, data: data, err: rerr})
	}
}

func dataPattern(n int, mod byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i) % mod
	}
	return b
}

func numberLines(n int) []byte {
	var b bytes.Buffer
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "%d\n", i)
	}
	return b.Bytes()[:n]
}

func TestRAR5Mixed(t *testing.T) {
	rc, err := OpenReader(testdata("rar5-lz.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	entries := readAllEntries(t, rc)
	if len(entries) != 4 {
		t.Fatalf("got %d entries, want 4", len(entries))
	}
	names := []string{"notes.txt", "docs/Readme.txt", "data.bin", "docs"}
	sizes := []int64{57, 43, 256, 0}
	dirs := []bool{false, false, false, true}
	for i, e := range entries {
		if e.err != nil {
			t.Fatalf("entry %d (%s): read error: %v", i, e.hdr.Name, e.err)
		}
		if e.hdr.Name != names[i] || e.hdr.IsDir != dirs[i] || e.hdr.UnPackedSize != sizes[i] {
			t.Errorf("entry %d = %+v, want name=%q dir=%v size=%d", i, e.hdr, names[i], dirs[i], sizes[i])
		}
		if e.hdr.UnKnownSize {
			t.Errorf("entry %d: unexpectedly unknown size", i)
		}
		if e.hdr.Encrypted {
			t.Errorf("entry %d: unexpectedly encrypted", i)
		}
		if e.hdr.LinkType != LinkNone {
			t.Errorf("entry %d: unexpected link type %v", i, e.hdr.LinkType)
		}
		if e.hdr.ModificationTime.Unix() != rar5Fixture {
			t.Errorf("entry %d: mtime = %v, want unix %d", i, e.hdr.ModificationTime, rar5Fixture)
		}
	}
	if string(entries[0].data) != noteText {
		t.Errorf("notes.txt = %q, want %q", entries[0].data, noteText)
	}
	if string(entries[1].data) != readmeText {
		t.Errorf("docs/Readme.txt = %q, want %q", entries[1].data, readmeText)
	}
	if !bytes.Equal(entries[2].data, dataPattern(256, 64)) {
		t.Errorf("data.bin content mismatch")
	}
	if entries[2].data[0] != 0 || entries[2].data[255] != 255%64 {
		t.Errorf("data.bin pattern anchors wrong: first=%d last=%d", entries[2].data[0], entries[2].data[255])
	}
	if len(entries[3].data) != 0 {
		t.Errorf("directory returned %d bytes", len(entries[3].data))
	}
	// Reading again after EOF keeps returning io.EOF.
	if _, err := rc.Next(); err != io.EOF {
		t.Errorf("Next after end = %v, want io.EOF", err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestRAR5Solid(t *testing.T) {
	rc, err := OpenReader(testdata("rar5-solid.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer rc.Close()
	entries := readAllEntries(t, rc)
	if len(entries) != 4 {
		t.Fatalf("got %d entries, want 4", len(entries))
	}
	want := []struct {
		name string
		data []byte
		dir  bool
	}{
		{"docs/Readme.txt", []byte(readmeText), false},
		{"notes.txt", []byte(noteText), false},
		{"data.bin", dataPattern(256, 64), false},
		{"docs", nil, true},
	}
	for i, w := range want {
		e := entries[i]
		if e.err != nil {
			t.Fatalf("entry %d (%s): %v", i, w.name, e.err)
		}
		if e.hdr.Name != w.name || e.hdr.IsDir != w.dir || e.hdr.UnPackedSize != int64(len(w.data)) {
			t.Errorf("entry %d header = %+v, want name=%q dir=%v size=%d", i, e.hdr, w.name, w.dir, len(w.data))
		}
		if !bytes.Equal(e.data, w.data) {
			t.Errorf("entry %d (%s) data mismatch: got %d bytes", i, w.name, len(e.data))
		}
	}
}

// TestRAR5SolidSkip verifies that solid entries which are never read are
// still decoded/drained correctly when advancing to the next entry.
func TestRAR5SolidSkip(t *testing.T) {
	rc, err := OpenReader(testdata("rar5-solid.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer rc.Close()
	var names []string
	for {
		h, err := rc.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		names = append(names, h.Name)
	}
	if strings.Join(names, ",") != "docs/Readme.txt,notes.txt,data.bin,docs" {
		t.Fatalf("names = %v", names)
	}

	// Partial read of the first entry, then skip the rest.
	rc2, err := OpenReader(testdata("rar5-solid.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer rc2.Close()
	h, err := rc2.Next()
	if err != nil || h.Name != "docs/Readme.txt" {
		t.Fatalf("first Next = %+v, %v", h, err)
	}
	var first [10]byte
	if _, err := io.ReadFull(rc2, first[:]); err != nil {
		t.Fatalf("partial read: %v", err)
	}
	if string(first[:]) != readmeText[:10] {
		t.Fatalf("partial data = %q", first[:])
	}
	h, err = rc2.Next()
	if err != nil || h.Name != "notes.txt" {
		t.Fatalf("second Next = %+v, %v", h, err)
	}
	rest, err := io.ReadAll(rc2)
	if err != nil || string(rest) != noteText {
		t.Fatalf("notes.txt = %q, %v", rest, err)
	}
}

func TestRAR3Subdirs(t *testing.T) {
	rc, err := OpenReader(testdata("rar3-subdirs.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	entries := readAllEntries(t, rc)
	rc.Close()
	if len(entries) != 10 {
		t.Fatalf("got %d entries, want 10", len(entries))
	}
	want := []struct {
		name  string
		data  string
		dir   bool
		mtime int64
	}{
		{"sub/dir2/file2.txt", file2Text, false, 1595246504},
		{"sub/with space/long fn.txt", longFnText, false, 1595246537},
		{uniDir + "/file.txt", fileText, false, 1595246820},
		{"sub/dir1/file1.txt", file1Text, false, 1595246493},
		{"sub/dir2", "", true, 1595246504},
		{"sub/with space", "", true, 1595246537},
		{"sub/empty", "", true, 1595246469},
		{uniDir, "", true, 1595246820},
		{"sub/dir1", "", true, 1595246493},
		{"sub", "", true, 1595246802},
	}
	for i, w := range want {
		e := entries[i]
		if e.err != nil {
			t.Fatalf("entry %d (%s): %v", i, w.name, e.err)
		}
		if e.hdr.Name != w.name || e.hdr.IsDir != w.dir || e.hdr.UnPackedSize != int64(len(w.data)) {
			t.Errorf("entry %d = %+v, want name=%q dir=%v size=%d", i, e.hdr, w.name, w.dir, len(w.data))
		}
		if string(e.data) != w.data {
			t.Errorf("entry %d (%s) = %q, want %q", i, w.name, e.data, w.data)
		}
		if e.hdr.ModificationTime.Unix() != w.mtime {
			t.Errorf("entry %d (%s) mtime = %v (%d), want %d", i, w.name, e.hdr.ModificationTime, e.hdr.ModificationTime.Unix(), w.mtime)
		}
		if e.hdr.LinkType != LinkNone {
			t.Errorf("entry %d: link type = %v", i, e.hdr.LinkType)
		}
		if w.dir {
			if e.hdr.UnixMode&os.ModeDir == 0 || e.hdr.UnixMode.Perm() != 0755 {
				t.Errorf("entry %d mode = %v, want dir 0755", i, e.hdr.UnixMode)
			}
		} else if e.hdr.UnixMode&os.ModeDir != 0 || e.hdr.UnixMode.Perm() != 0644 {
			t.Errorf("entry %d mode = %v, want file 0644", i, e.hdr.UnixMode)
		}
	}
}

func TestRAR3Symlink(t *testing.T) {
	rc, err := OpenReader(testdata("rar3-symlink.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	entries := readAllEntries(t, rc)
	rc.Close()
	if len(entries) != 3 {
		t.Fatalf("got %d entries, want 3", len(entries))
	}
	// data_link -> "data.txt" (symlink), data.txt -> "data\n", random_link -> "../random123"
	if entries[0].hdr.Name != "data_link" || entries[1].hdr.Name != "data.txt" || entries[2].hdr.Name != "random_link" {
		t.Fatalf("unexpected names: %q %q %q", entries[0].hdr.Name, entries[1].hdr.Name, entries[2].hdr.Name)
	}
	if entries[0].hdr.LinkType != LinkSymlink {
		t.Errorf("data_link LinkType = %v, want LinkSymlink", entries[0].hdr.LinkType)
	}
	if entries[0].hdr.UnixMode&os.ModeSymlink == 0 {
		t.Errorf("data_link UnixMode = %v, want ModeSymlink", entries[0].hdr.UnixMode)
	}
	if entries[0].hdr.IsDir {
		t.Errorf("data_link reported as directory")
	}
	if entries[1].hdr.LinkType != LinkNone || entries[1].hdr.UnixMode&os.ModeSymlink != 0 {
		t.Errorf("data.txt reported as link: %+v", entries[1].hdr)
	}
	if entries[2].hdr.LinkType != LinkSymlink {
		t.Errorf("random_link LinkType = %v, want LinkSymlink", entries[2].hdr.LinkType)
	}
	if entries[0].err != nil || string(entries[0].data) != "data.txt" {
		t.Errorf("data_link data = %q, %v", entries[0].data, entries[0].err)
	}
	if entries[1].err != nil || string(entries[1].data) != "data\n" {
		t.Errorf("data.txt data = %q, %v", entries[1].data, entries[1].err)
	}
	if entries[2].err != nil || string(entries[2].data) != "../random123" {
		t.Errorf("random_link data = %q, %v", entries[2].data, entries[2].err)
	}
}

func TestRAR5Symlink(t *testing.T) {
	rc, err := OpenReader(testdata("rar5-symlink.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer rc.Close()
	h, err := rc.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if h.Name != "data_link" || h.LinkType != LinkSymlink || h.UnixMode&os.ModeSymlink == 0 || h.IsDir {
		t.Errorf("data_link header = %+v, want symlink", h)
	}
	if h.UnixMode.Perm() != 0777 {
		t.Errorf("data_link perm = %v, want 0777", h.UnixMode.Perm())
	}
	// Symlink entries carry no stored payload; reading must not invent data.
	if data, err := io.ReadAll(rc); err == nil {
		t.Errorf("reading symlink entry returned %d bytes without error", len(data))
	} else if !errors.Is(err, ErrShortData) {
		t.Errorf("reading symlink entry: %v, want ErrShortData", err)
	}
	h, err = rc.Next()
	if err != nil || h.Name != "data.txt" || h.IsDir || h.LinkType != LinkNone {
		t.Fatalf("data.txt header = %+v, %v", h, err)
	}
	data, err := io.ReadAll(rc)
	if err != nil || string(data) != "data\n" {
		t.Errorf("data.txt = %q, %v", data, err)
	}
	h, err = rc.Next()
	if err != nil || h.Name != "random_link" || h.LinkType != LinkSymlink {
		t.Fatalf("random_link header = %+v, %v", h, err)
	}
	if h.UnixMode&os.ModeSymlink == 0 {
		t.Errorf("random_link UnixMode = %v, want ModeSymlink", h.UnixMode)
	}
	if h, err = rc.Next(); err != io.EOF {
		t.Errorf("Next after last entry = %+v, %v, want io.EOF", h, err)
	}
}

func TestRAR5EvilLink(t *testing.T) {
	rc, err := OpenReader(testdata("rar5-evil-link.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer rc.Close()
	h, err := rc.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if h.Name != "up" || h.LinkType != LinkSymlink || h.UnixMode&os.ModeSymlink == 0 {
		t.Errorf("up header = %+v, want symlink", h)
	}
	if data, err := io.ReadAll(rc); err != nil || len(data) != 0 {
		t.Errorf("up data = %d bytes, %v; want empty without error", len(data), err)
	}
	h, err = rc.Next()
	if err != nil {
		t.Fatalf("Next: %v", err)
	}
	if h.Name != "up/pwned.txt" || h.LinkType != LinkNone || h.IsDir || h.UnPackedSize != 23 {
		t.Errorf("up/pwned.txt header = %+v", h)
	}
	data, err := io.ReadAll(rc)
	if err != nil || string(data) != pwnedText {
		t.Errorf("up/pwned.txt = %q, %v; want %q", data, err, pwnedText)
	}
	if _, err := rc.Next(); err != io.EOF {
		t.Errorf("Next = %v, want io.EOF", err)
	}
}

func TestEncryptedEntry(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func() (archiveReader, error)
	}{
		{"OpenReader", func() (archiveReader, error) { return OpenReader(testdata("rar5-enc.rar"), Options{}) }},
		{"NewReader", func() (archiveReader, error) {
			b, err := os.ReadFile(testdata("rar5-enc.rar"))
			if err != nil {
				return nil, err
			}
			return NewReader(bytes.NewReader(b), Options{})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ar, err := tc.open()
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			defer ar.Close()
			h, err := ar.Next()
			if err != nil {
				t.Fatalf("Next: %v", err)
			}
			if !h.Encrypted {
				t.Errorf("header.Encrypted = false, want true (%+v)", h)
			}
			if h.Name != "notes.txt" {
				t.Errorf("Name = %q", h.Name)
			}
			if _, err := io.ReadAll(ar); !errors.Is(err, ErrArchivedFileEncrypted) {
				t.Errorf("ReadAll error = %v, want ErrArchivedFileEncrypted", err)
			}
		})
	}
}

func TestEncryptedHeaders(t *testing.T) {
	if _, err := OpenReader(testdata("rar5-henc.rar"), Options{}); !errors.Is(err, ErrArchiveEncrypted) {
		t.Errorf("OpenReader error = %v, want ErrArchiveEncrypted", err)
	}
	b, err := os.ReadFile(testdata("rar5-henc.rar"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewReader(bytes.NewReader(b), Options{}); !errors.Is(err, ErrArchiveEncrypted) {
		t.Errorf("NewReader error = %v, want ErrArchiveEncrypted", err)
	}
}

func TestMultiVolume(t *testing.T) {
	rc, err := OpenReader(testdata("multi.part01.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	entries := readAllEntries(t, rc)
	if err := rc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d entries, want 1", len(entries))
	}
	e := entries[0]
	if e.err != nil {
		t.Fatalf("read error: %v", e.err)
	}
	if e.hdr.Name != "test.txt" || e.hdr.UnPackedSize != 8895 || e.hdr.IsDir {
		t.Errorf("header = %+v", e.hdr)
	}
	want := numberLines(8895)
	if len(want) != 8895 || !bytes.Equal(e.data, want) {
		t.Errorf("content mismatch: len=%d", len(e.data))
	}
	if e.data[0] != '0' || !bytes.HasSuffix(e.data, []byte("2000\n")) {
		t.Errorf("content pattern anchors wrong")
	}
	if e.hdr.ModificationTime.Unix() != 1746451747 {
		t.Errorf("mtime = %v, want unix 1746451747", e.hdr.ModificationTime)
	}
}

func TestMultiVolumeNewReaderFails(t *testing.T) {
	b, err := os.ReadFile(testdata("multi.part01.rar"))
	if err != nil {
		t.Fatal(err)
	}
	rd, err := NewReader(bytes.NewReader(b), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	h, err := rd.Next()
	if err != nil || h.Name != "test.txt" || h.UnPackedSize != 8895 {
		t.Fatalf("Next = %+v, %v", h, err)
	}
	data, err := io.ReadAll(rd)
	if !errors.Is(err, ErrMultiVolume) {
		t.Errorf("ReadAll error = %v, want ErrMultiVolume", err)
	}
	if len(data) == 0 || len(data) >= 8895 {
		t.Errorf("got %d bytes before volume boundary, want 0 < n < 8895", len(data))
	}
	// The partial data must still be a prefix of the real content.
	if !bytes.Equal(data, numberLines(8895)[:len(data)]) {
		t.Errorf("partial data mismatch")
	}
}

func TestLaterVolumeRejected(t *testing.T) {
	if _, err := OpenReader(testdata("multi.part02.rar"), Options{}); !errors.Is(err, ErrNotFirstVolume) {
		t.Errorf("OpenReader(part02) error = %v, want ErrNotFirstVolume", err)
	}
	b, err := os.ReadFile(testdata("multi.part02.rar"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewReader(bytes.NewReader(b), Options{}); !errors.Is(err, ErrNotFirstVolume) {
		t.Errorf("NewReader(part02) error = %v, want ErrNotFirstVolume", err)
	}
	// A later volume of a 5-part solid archive is rejected as well.
	if _, err := OpenReader(testdata("gen-rar5-solidmulti5.part03.rar"), Options{}); !errors.Is(err, ErrNotFirstVolume) {
		t.Errorf("OpenReader(part03) error = %v, want ErrNotFirstVolume", err)
	}
}

func TestMissingNextVolume(t *testing.T) {
	dir := t.TempDir()
	src, err := os.ReadFile(testdata("multi.part01.rar"))
	if err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(dir, "multi.part01.rar")
	if err := os.WriteFile(first, src, 0644); err != nil {
		t.Fatal(err)
	}
	rc, err := OpenReader(first, Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer rc.Close()
	h, err := rc.Next()
	if err != nil || h.Name != "test.txt" {
		t.Fatalf("Next = %+v, %v", h, err)
	}
	if _, err := io.ReadAll(rc); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadAll error = %v, want fs.ErrNotExist", err)
	}
}

func TestGeneratedArchives(t *testing.T) {
	sums := map[string]string{
		"dir/rep.bin":  "528af229f00bde1286ced85ee30f93769f7a480b3296dfbd3df7c5c3f705e685",
		"dir/text.txt": "c848198a956541963b17d702f43ec5e64d0d66121cf82a544572c552082f85e2",
		"program.exe":  "813e5b63a9fb48835803305f5ba68ba2effea2df712e6d2a6cf1e78f41a5badf",
		"sound.pcm":    "a65b3912ff13e82bbd821ade14c81114557ace995316bb80a35beca8302f5a9f",
		"dir":          "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	}
	for _, arc := range []struct {
		file  string
		names []string
	}{
		{"gen-rar5-m3.rar", []string{"dir/rep.bin", "dir/text.txt", "program.exe", "sound.pcm", "dir"}},
		{"gen-rar5-solidmulti5.part01.rar", []string{"dir/text.txt", "program.exe", "dir/rep.bin", "sound.pcm", "dir"}},
	} {
		rc, err := OpenReader(testdata(arc.file), Options{})
		if err != nil {
			t.Fatalf("%s: OpenReader: %v", arc.file, err)
		}
		entries := readAllEntries(t, rc)
		rc.Close()
		if len(entries) != len(arc.names) {
			t.Fatalf("%s: got %d entries, want %d", arc.file, len(entries), len(arc.names))
		}
		for i, e := range entries {
			if e.err != nil {
				t.Errorf("%s[%d] (%s): %v", arc.file, i, e.hdr.Name, e.err)
			}
			if e.hdr.Name != arc.names[i] {
				t.Errorf("%s[%d] name = %q, want %q", arc.file, i, e.hdr.Name, arc.names[i])
			}
			sum := sha256.Sum256(e.data)
			if got := hex.EncodeToString(sum[:]); got != sums[e.hdr.Name] {
				t.Errorf("%s[%d] (%s) sha256 = %s, want %s", arc.file, i, e.hdr.Name, got, sums[e.hdr.Name])
			}
		}
	}
}

// TestGeneratedSolidMultiVolumeSkip reads only the last entry of a 5-volume
// solid archive, forcing the decoder to drain all preceding solid entries.
func TestGeneratedSolidMultiVolumeSkip(t *testing.T) {
	rc, err := OpenReader(testdata("gen-rar5-solidmulti5.part01.rar"), Options{})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer rc.Close()
	for {
		h, err := rc.Next()
		if err == io.EOF {
			t.Fatalf("reached EOF without finding dir entry")
		}
		if err != nil {
			t.Fatalf("Next: %v", err)
		}
		if h.Name == "dir" {
			if !h.IsDir {
				t.Errorf("dir entry IsDir = false")
			}
			break
		}
	}
	if _, err := rc.Next(); err != io.EOF {
		t.Errorf("Next after dir = %v, want io.EOF", err)
	}
}

// plainReader hides io.Seeker/io.ByteReader from the rar package.
type plainReader struct{ r io.Reader }

func (p plainReader) Read(b []byte) (int, error) { return p.r.Read(b) }

func TestNewReaderAllFixtures(t *testing.T) {
	files := []string{
		"rar5-lz.rar", "rar5-solid.rar", "rar3-subdirs.rar", "rar3-symlink.rar",
		"rar5-symlink.rar", "rar5-evil-link.rar", "rar5-enc.rar", "gen-rar5-m3.rar",
	}
	for _, fn := range files {
		t.Run(fn, func(t *testing.T) {
			b, err := os.ReadFile(testdata(fn))
			if err != nil {
				t.Fatal(err)
			}
			rc, err := OpenReader(testdata(fn), Options{})
			if err != nil {
				t.Fatal(err)
			}
			want := readAllEntries(t, rc)
			rc.Close()

			rd, err := NewReader(plainReader{bytes.NewReader(b)}, Options{})
			if err != nil {
				t.Fatalf("NewReader: %v", err)
			}
			got := readAllEntries(t, rd)
			rd.Close()
			if len(got) != len(want) {
				t.Fatalf("got %d entries, want %d", len(got), len(want))
			}
			for i := range want {
				if got[i].hdr != want[i].hdr || !bytes.Equal(got[i].data, want[i].data) ||
					(got[i].err == nil) != (want[i].err == nil) {
					t.Errorf("entry %d differs: got %+v (%d bytes, err=%v), want %+v (%d bytes, err=%v)",
						i, got[i].hdr, len(got[i].data), got[i].err, want[i].hdr, len(want[i].data), want[i].err)
				}
			}
		})
	}
}

func TestSFXPrefix(t *testing.T) {
	b, err := os.ReadFile(testdata("rar5-lz.rar"))
	if err != nil {
		t.Fatal(err)
	}
	prefix := bytes.Repeat([]byte{0x90}, 777) // arbitrary stub bytes
	rd, err := NewReader(plainReader{bytes.NewReader(append(prefix, b...))}, Options{})
	if err != nil {
		t.Fatalf("NewReader with SFX prefix: %v", err)
	}
	defer rd.Close()
	entries := readAllEntries(t, rd)
	if len(entries) != 4 || string(entries[0].data) != noteText {
		t.Fatalf("SFX archive decoded incorrectly: %d entries", len(entries))
	}
	if _, err := NewReader(bytes.NewReader(append(prefix, b...)), Options{}); err != nil {
		t.Fatalf("NewReader(seeker) with SFX prefix: %v", err)
	}
}

func TestBadStoredChecksum(t *testing.T) {
	b, err := os.ReadFile(testdata("rar5-lz.rar"))
	if err != nil {
		t.Fatal(err)
	}
	idx := bytes.Index(b, []byte(noteText[:10]))
	if idx < 0 {
		t.Fatal("stored notes.txt data not found in fixture")
	}
	corrupt := append([]byte(nil), b...)
	corrupt[idx] ^= 0x01
	rd, err := NewReader(bytes.NewReader(corrupt), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	h, err := rd.Next()
	if err != nil || h.Name != "notes.txt" {
		t.Fatalf("Next = %+v, %v", h, err)
	}
	data, err := io.ReadAll(rd)
	if !errors.Is(err, ErrBadChecksum) {
		t.Errorf("ReadAll error = %v, want ErrBadChecksum", err)
	}
	if len(data) != len(noteText) {
		t.Errorf("read %d bytes before checksum failure, want %d", len(data), len(noteText))
	}
}

func TestBadCompressedChecksum(t *testing.T) {
	b, err := os.ReadFile(testdata("rar5-lz.rar"))
	if err != nil {
		t.Fatal(err)
	}
	// Flip a byte in the middle of data.bin's compressed payload; the entry
	// must fail either during decompression or at the checksum.
	idx := bytes.Index(b, []byte{0xc4, 0xdd, 0x43, 0x02, 0xf2, 0x33, 0xf7})
	if idx < 0 {
		t.Fatal("data.bin payload not found")
	}
	corrupt := append([]byte(nil), b...)
	corrupt[idx+40] ^= 0xff
	rd, err := NewReader(bytes.NewReader(corrupt), Options{})
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	defer rd.Close()
	for {
		h, err := rd.Next()
		if err != nil {
			// The corruption may surface while scanning the following header.
			break
		}
		_, rerr := io.ReadAll(rd)
		if h.Name == "data.bin" {
			if rerr == nil {
				t.Errorf("corrupted data.bin decoded without error")
			}
			break
		}
		if rerr != nil {
			break
		}
	}
}

func TestBadHeaderCRC(t *testing.T) {
	b, err := os.ReadFile(testdata("rar5-lz.rar"))
	if err != nil {
		t.Fatal(err)
	}
	corrupt := append([]byte(nil), b...)
	corrupt[14] ^= 0x01 // inside main archive header
	if _, err := NewReader(bytes.NewReader(corrupt), Options{}); !errors.Is(err, ErrBadHeaderCRC) {
		t.Errorf("RAR5 corrupt header error = %v, want ErrBadHeaderCRC", err)
	}

	b3, err := os.ReadFile(testdata("rar3-subdirs.rar"))
	if err != nil {
		t.Fatal(err)
	}
	corrupt3 := append([]byte(nil), b3...)
	corrupt3[25] ^= 0x01 // inside first file header
	if _, err := NewReader(bytes.NewReader(corrupt3), Options{}); !errors.Is(err, ErrBadHeaderCRC) {
		t.Errorf("RAR3 corrupt header error = %v, want ErrBadHeaderCRC", err)
	}
}

func TestNoSignature(t *testing.T) {
	for _, data := range [][]byte{
		nil,
		[]byte("hello world"),
		[]byte("Rar!\x1a\x07"),
		[]byte("Rar!\x1a\x07\x02\x00rest"),
	} {
		if _, err := NewReader(bytes.NewReader(data), Options{}); !errors.Is(err, ErrNoSignature) {
			t.Errorf("NewReader(%q) error = %v, want ErrNoSignature", data, err)
		}
	}
	if _, err := OpenReader("testdata/does-not-exist.rar", Options{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("OpenReader(missing) error = %v, want fs.ErrNotExist", err)
	}
}

func TestDictionaryLimit(t *testing.T) {
	// Stored entries do not need a dictionary; the compressed entry in this
	// archive has a header window of 128 KiB (clamped to its 256-byte size).
	rc, err := OpenReader(testdata("rar5-lz.rar"), Options{MaxDictionarySize: 64})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer rc.Close()
	for _, want := range []string{"notes.txt", "docs/Readme.txt"} {
		h, err := rc.Next()
		if err != nil || h.Name != want {
			t.Fatalf("Next = %+v, %v; want %s", h, err, want)
		}
		if data, err := io.ReadAll(rc); err != nil || len(data) == 0 {
			t.Fatalf("%s: %d bytes, %v", want, len(data), err)
		}
	}
	if _, err := rc.Next(); !errors.Is(err, ErrDictionaryTooLarge) {
		t.Errorf("Next for compressed entry with tiny max dictionary = %v, want ErrDictionaryTooLarge", err)
	}

	// Solid entry with a 1 MiB window must be rejected before allocating it.
	rc2, err := OpenReader(testdata("rar5-solid.rar"), Options{MaxDictionarySize: 1 << 16})
	if err != nil {
		t.Fatalf("OpenReader(solid): %v", err)
	}
	defer rc2.Close()
	if _, err := rc2.Next(); err != nil {
		t.Fatalf("first Next: %v", err)
	}
	if _, err := io.ReadAll(rc2); err != nil {
		t.Fatalf("first read: %v", err)
	}
	if _, err := rc2.Next(); !errors.Is(err, ErrDictionaryTooLarge) {
		t.Errorf("Next for solid entry with large window = %v, want ErrDictionaryTooLarge", err)
	}
}

func TestSmallBuffer(t *testing.T) {
	rc, err := OpenReader(testdata("rar5-solid.rar"), Options{BufferSize: 1})
	if err != nil {
		t.Fatalf("OpenReader: %v", err)
	}
	defer rc.Close()
	entries := readAllEntries(t, rc)
	if len(entries) != 4 || string(entries[1].data) != noteText {
		t.Fatalf("small-buffer decode failed: %d entries", len(entries))
	}
}

func TestClosedReader(t *testing.T) {
	rc, err := OpenReader(testdata("rar5-lz.rar"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := rc.Next(); !errors.Is(err, ErrClosed) {
		t.Errorf("Next after Close = %v, want ErrClosed", err)
	}
	if _, err := rc.Read(make([]byte, 4)); !errors.Is(err, ErrClosed) {
		t.Errorf("Read after Close = %v, want ErrClosed", err)
	}
}

// TestTruncatedAndCorrupted feeds truncated and mutated archives through the
// reader and verifies that it never panics, never hangs and reports errors.
func TestTruncatedAndCorrupted(t *testing.T) {
	files := []string{
		"rar5-lz.rar", "rar5-solid.rar", "rar3-subdirs.rar", "rar3-symlink.rar",
		"rar5-symlink.rar", "rar5-evil-link.rar", "rar5-enc.rar", "rar5-henc.rar",
	}
	for _, fn := range files {
		orig, err := os.ReadFile(testdata(fn))
		if err != nil {
			t.Fatal(err)
		}
		// Truncations at many lengths. Every step must terminate cleanly.
		for n := 0; n <= len(orig); n += 1 + len(orig)/97 {
			data := orig[:n]
			exercise(t, fmt.Sprintf("%s truncated to %d", fn, n), data)
		}
		// Single-byte mutations spread across the archive.
		for i := 0; i < len(orig); i += 1 + len(orig)/61 {
			for _, mask := range []byte{0x01, 0x80, 0xff} {
				data := append([]byte(nil), orig...)
				data[i] ^= mask
				exercise(t, fmt.Sprintf("%s mutated at %d^%02x", fn, i, mask), data)
			}
		}
	}
}

// exercise opens data as an archive and reads every entry, recovering from
// panics so that a crash is reported as a test failure.
func exercise(t *testing.T, label string, data []byte) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s: panic: %v", label, r)
		}
	}()
	rd, err := NewReader(bytes.NewReader(data), Options{MaxDictionarySize: 1 << 20})
	if err != nil {
		return
	}
	defer rd.Close()
	for i := 0; i < 64; i++ {
		h, err := rd.Next()
		if err != nil {
			return
		}
		if h.UnPackedSize > 1<<22 {
			// Do not try to materialise absurd sizes from fuzzed headers.
			return
		}
		buf := make([]byte, 32<<10)
		for n := 0; n < 64; n++ {
			if _, err := rd.Read(buf); err != nil {
				break
			}
		}
	}
}

func TestRandomInputs(t *testing.T) {
	rng := rand.New(rand.NewSource(12345))
	for i := 0; i < 200; i++ {
		n := rng.Intn(512)
		data := make([]byte, 8+n)
		copy(data, "Rar!\x1a\x07\x01\x00")
		rng.Read(data[8:])
		exercise(t, fmt.Sprintf("random rar5 #%d", i), data)
		data3 := make([]byte, 7+n)
		copy(data3, "Rar!\x1a\x07\x00")
		rng.Read(data3[7:])
		exercise(t, fmt.Sprintf("random rar3 #%d", i), data3)
	}
}

func TestVolumeNaming(t *testing.T) {
	newNames := []struct{ in, want string }{
		{"multi.part01.rar", "multi.part02.rar"},
		{"multi.part09.rar", "multi.part10.rar"},
		{"multi.part99.rar", "multi.part100.rar"},
		{"a.part1.rar", "a.part2.rar"},
		{"archive.rar", "archive.rar"},
		{"gen-rar5-solidmulti5.part01.rar", "gen-rar5-solidmulti5.part02.rar"},
		{"x.part01of02.rar", "x.part02of02.rar"},
		{"vol01.part02.rar", "vol01.part03.rar"},
	}
	for _, tc := range newNames {
		if got := nextNewVolumeName(tc.in); got != tc.want {
			t.Errorf("nextNewVolumeName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	oldNames := []struct{ in, want string }{
		{"archive.rar", "archive.r00"},
		{"archive.r00", "archive.r01"},
		{"archive.r09", "archive.r10"},
		{"archive.r19", "archive.r20"},
		{"archive.r99", "archive.s00"},
		{"archive.s99", "archive.t00"},
		{"archive.z99", "archive.{00"}, // char after 'z' increments numerically
		{"archive.099", "archive.100"},
		{"archive.s9a", "archive.s00"}, // not a numbered extension: restart at 00
		{"noext", "noext"},
	}
	for _, tc := range oldNames {
		if got := nextOldVolumeName(tc.in); got != tc.want {
			t.Errorf("nextOldVolumeName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := fixVolumeExtension("setup.exe"); got != "setup.rar" {
		t.Errorf("fixVolumeExtension(setup.exe) = %q", got)
	}
	if got := fixVolumeExtension("archive.part01.rar"); got != "archive.part01.rar" {
		t.Errorf("fixVolumeExtension(archive.part01.rar) = %q", got)
	}
}

func TestDOSAndFiletimeConversions(t *testing.T) {
	// 2020-07-20 12:34:56 local time encoded as DOS timestamp.
	dos := uint32((2020-1980)<<25 | int(time.July)<<21 | 20<<16 | 12<<11 | 34<<5 | 56/2)
	tm := parseDosTime(dos)
	if tm.Year() != 2020 || tm.Month() != time.July || tm.Day() != 20 || tm.Hour() != 12 || tm.Minute() != 34 || tm.Second() != 56 {
		t.Errorf("parseDosTime = %v", tm)
	}
	// 1970-01-01T00:00:00Z as a Windows FILETIME.
	ft := uint64(116444736000000000)
	got := filetimeToTime(ft)
	if got.Unix() != 0 || got.Nanosecond() != 0 {
		t.Errorf("filetimeToTime(epoch) = %v", got)
	}
	got = filetimeToTime(ft + 123456789)
	if got.Unix() != 12 || got.Nanosecond() != 345678900 {
		t.Errorf("filetimeToTime(epoch+1234567890ns) = %v (unix %d ns %d)", got, got.Unix(), got.Nanosecond())
	}
}

func BenchmarkDecodeRAR5LZ(b *testing.B) {
	data, err := os.ReadFile(testdata("rar5-lz.rar"))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rd, err := NewReader(bytes.NewReader(data), Options{})
		if err != nil {
			b.Fatal(err)
		}
		for {
			if _, err := rd.Next(); err == io.EOF {
				break
			} else if err != nil {
				b.Fatal(err)
			}
			if _, err := io.Copy(io.Discard, rd); err != nil {
				b.Fatal(err)
			}
		}
		rd.Close()
	}
}

func BenchmarkDecodeSolid(b *testing.B) {
	data, err := os.ReadFile(testdata("gen-rar5-m3.rar"))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rd, err := NewReader(bytes.NewReader(data), Options{})
		if err != nil {
			b.Fatal(err)
		}
		for {
			if _, err := rd.Next(); err == io.EOF {
				break
			} else if err != nil {
				b.Fatal(err)
			}
			if _, err := io.Copy(io.Discard, rd); err != nil {
				b.Fatal(err)
			}
		}
		rd.Close()
	}
}
