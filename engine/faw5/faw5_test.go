package faw5

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testData(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte((i*31 + i/97*7 + (i%251)*3) & 0xff)
	}
	return b
}

func writeTestFile(t *testing.T, root, name string, data []byte, mode fs.FileMode, mt time.Time) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mt, mt); err != nil {
		t.Fatal(err)
	}
}

type treeWant struct {
	files map[string][]byte
	dirs  map[string]bool
}

func makeTree(t *testing.T) (root string, want treeWant) {
	t.Helper()
	root = t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub", "nested"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(src, "emptydir"), 0755); err != nil {
		t.Fatal(err)
	}
	big := testData(180000)
	other := testData(70000)
	mt := time.Unix(1700000000, 0).UTC()
	writeTestFile(t, src, "a.bin", big, 0640, mt)
	writeTestFile(t, src, "dup.bin", big, 0600, mt)
	writeTestFile(t, src, "empty.bin", nil, 0644, mt)
	writeTestFile(t, src, "c.txt", []byte("hello faw5\n"), 0644, mt)
	writeTestFile(t, src, "sub/d.bin", other, 0644, mt)
	writeTestFile(t, src, "sub/nested/файл.txt", []byte("привет мир"), 0600, mt)
	for _, d := range []string{"sub/nested", "sub", "emptydir", "."} {
		if err := os.Chtimes(filepath.Join(src, d), mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	want = treeWant{
		files: map[string][]byte{
			"src/a.bin":               big,
			"src/dup.bin":             big,
			"src/empty.bin":           {},
			"src/c.txt":               []byte("hello faw5\n"),
			"src/sub/d.bin":           other,
			"src/sub/nested/файл.txt": []byte("привет мир"),
		},
		dirs: map[string]bool{
			"src":            true,
			"src/sub":        true,
			"src/sub/nested": true,
			"src/emptydir":   true,
		},
	}
	return src, want
}

func openBytes(t *testing.T, data []byte, opts OpenOptions) *Archive {
	t.Helper()
	a, err := OpenReaderAt(bytes.NewReader(data), int64(len(data)), opts)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return a
}

func readEntry(t *testing.T, a *Archive, name string) []byte {
	t.Helper()
	rc, err := a.Open(name)
	if err != nil {
		t.Fatalf("open entry %q: %v", name, err)
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read entry %q: %v", name, err)
	}
	if err := rc.Close(); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestRoundTripAllCodecs(t *testing.T) {
	src, want := makeTree(t)
	codecs := []Codec{CodecStore, CodecAuto, CodecFE1, CodecZstd}
	for _, codec := range codecs {
		opts := DefaultOptions()
		opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 4096, 8192, 16384
		opts.Codec = codec
		var buf bytes.Buffer
		st, err := Pack(&buf, []string{src}, opts)
		if err != nil {
			t.Fatalf("codec %v pack: %v", codec, err)
		}
		if st.Files != len(want.files) || st.Dirs != len(want.dirs) || st.DedupSaved == 0 {
			t.Fatalf("codec %v stats: %+v", codec, st)
		}
		if st.RawBytes != uint64(180000*2+70000+len("hello faw5\n")+len("привет мир")) {
			t.Fatalf("codec %v raw bytes %d", codec, st.RawBytes)
		}
		a := openBytes(t, buf.Bytes(), OpenOptions{})
		if a.Stats() != st {
			t.Fatalf("codec %v archive stats mismatch: %+v vs %+v", codec, a.Stats(), st)
		}
		if err := a.Verify(); err != nil {
			t.Fatalf("codec %v verify: %v", codec, err)
		}
		entries := a.Entries()
		if len(entries) != len(want.files)+len(want.dirs) {
			t.Fatalf("codec %v entries %d", codec, len(entries))
		}
		for name, data := range want.files {
			e, ok := a.Entry(name)
			if !ok || e.IsDir || e.Size != uint64(len(data)) {
				t.Fatalf("codec %v entry %q: %+v ok=%v", codec, name, e, ok)
			}
			got := readEntry(t, a, name)
			if !bytes.Equal(got, data) {
				t.Fatalf("codec %v content mismatch %q", codec, name)
			}
		}
		for name := range want.dirs {
			e, ok := a.Entry(name)
			if !ok || !e.IsDir || !e.Mode.IsDir() {
				t.Fatalf("codec %v dir %q: %+v ok=%v", codec, name, e, ok)
			}
		}
		if _, ok := a.Entry("missing"); ok {
			t.Fatal("unexpected entry")
		}
		if _, err := a.Open("missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing open err=%v", err)
		}
		if _, err := a.Open("src"); err == nil {
			t.Fatal("opening directory should fail")
		}
		if err := a.Close(); err != nil {
			t.Fatal(err)
		}
		if err := a.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDeterministicAndExtract(t *testing.T) {
	src, want := makeTree(t)
	opts := DefaultOptions()
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 4096, 8192, 16384
	var b1, b2 bytes.Buffer
	if _, err := Pack(&b1, []string{src}, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := Pack(&b2, []string{src}, opts); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1.Bytes(), b2.Bytes()) {
		x, y := b1.Bytes(), b2.Bytes()
		idx := -1
		for i := range x {
			if i >= len(y) || x[i] != y[i] {
				idx = i
				break
			}
		}
		t.Fatalf("plain archive is not deterministic len=%d/%d first diff=%d idxoff=%d", len(x), len(y), idx, binary.LittleEndian.Uint64(x[56:64]))
	}
	_ = b1
	a := openBytes(t, b1.Bytes(), OpenOptions{})
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := a.ExtractTo(dst, ExtractOptions{}); err != nil {
		t.Fatalf("extract: %v", err)
	}
	for name, data := range want.files {
		p := filepath.Join(dst, filepath.FromSlash(name))
		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read extracted %q: %v", name, err)
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("extracted content mismatch %q", name)
		}
		info, err := os.Lstat(p)
		if err != nil {
			t.Fatal(err)
		}
		e, _ := a.Entry(name)
		if info.Mode().Perm() != e.Mode.Perm() {
			t.Fatalf("mode mismatch %q: %v vs %v", name, info.Mode().Perm(), e.Mode.Perm())
		}
	}
	for name := range want.dirs {
		info, err := os.Lstat(filepath.Join(dst, filepath.FromSlash(name)))
		if err != nil || !info.IsDir() {
			t.Fatalf("dir %q missing: %v", name, err)
		}
	}
	if err := a.ExtractTo(dst, ExtractOptions{}); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("overwrite=false err=%v", err)
	}
	writeTestFile(t, dst, "src/c.txt", []byte("old"), 0644, time.Now())
	if err := a.ExtractTo(dst, ExtractOptions{Overwrite: true}); err != nil {
		t.Fatalf("overwrite=true: %v", err)
	}
	if got := readEntry(t, a, "src/c.txt"); !bytes.Equal(got, []byte("hello faw5\n")) {
		t.Fatal("original changed")
	}
	got, _ := os.ReadFile(filepath.Join(dst, "src", "c.txt"))
	if !bytes.Equal(got, []byte("hello faw5\n")) {
		t.Fatal("overwrite failed")
	}
}

func TestEncryption(t *testing.T) {
	src, want := makeTree(t)
	opts := DefaultOptions()
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 8192, 16384, 32768
	opts.Password = []byte("correct horse battery staple")
	var buf bytes.Buffer
	st, err := Pack(&buf, []string{src}, opts)
	if err != nil {
		t.Fatalf("pack: %v", err)
	}
	blob := buf.Bytes()
	if !bytes.Equal(blob[0:8], []byte("FAWUSK\r\n")) || blob[8] != Version || blob[9]&flagEncrypted == 0 {
		t.Fatal("bad encrypted header")
	}
	if bytes.Contains(blob, []byte("c.txt")) || bytes.Contains(blob, []byte("hello faw5")) {
		t.Fatal("plaintext leaked into encrypted archive")
	}
	if _, err := OpenReaderAt(bytes.NewReader(blob), int64(len(blob)), OpenOptions{}); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("missing password err=%v", err)
	}
	if _, err := OpenReaderAt(bytes.NewReader(blob), int64(len(blob)), OpenOptions{Password: []byte("wrong")}); !errors.Is(err, ErrPasswordWrong) {
		t.Fatalf("wrong password err=%v", err)
	}
	a := openBytes(t, blob, OpenOptions{Password: opts.Password})
	if a.Stats() != st {
		t.Fatalf("stats mismatch")
	}
	if err := a.Verify(); err != nil {
		t.Fatalf("verify: %v", err)
	}
	for name, data := range want.files {
		if got := readEntry(t, a, name); !bytes.Equal(got, data) {
			t.Fatalf("encrypted content mismatch %q", name)
		}
	}
	// Payload tamper is detected on read/verify.
	badPayload := append([]byte(nil), blob...)
	badPayload[200] ^= 0x80
	ab := openBytes(t, badPayload, OpenOptions{Password: opts.Password})
	if err := ab.Verify(); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("payload tamper verify err=%v", err)
	}
	if _, err := io.ReadAll(mustOpen(t, ab, "src/a.bin")); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("payload tamper read err=%v", err)
	}
	// Metadata/trailer tamper is rejected at open.
	off := binary.LittleEndian.Uint64(blob[56:64])
	badMeta := append([]byte(nil), blob...)
	badMeta[int(off)] ^= 0x01
	if _, err := OpenReaderAt(bytes.NewReader(badMeta), int64(len(badMeta)), OpenOptions{Password: opts.Password}); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("metadata tamper open err=%v", err)
	}
	// Extract encrypted.
	dst := t.TempDir()
	if err := a.ExtractTo(dst, ExtractOptions{}); err != nil {
		t.Fatalf("encrypted extract: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dst, "src", "c.txt"))
	if err != nil || !bytes.Equal(got, want.files["src/c.txt"]) {
		t.Fatalf("extract content err=%v", err)
	}
}

func mustOpen(t *testing.T, a *Archive, name string) io.Reader {
	t.Helper()
	rc, err := a.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	return rc
}

func TestPlainHeaderAndPasswordIgnored(t *testing.T) {
	src, _ := makeTree(t)
	var buf bytes.Buffer
	if _, err := Pack(&buf, []string{src}, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	a := openBytes(t, buf.Bytes(), OpenOptions{Password: []byte("ignored")})
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
	// Corrupt magic/version/flags must fail.
	blob := buf.Bytes()
	for _, tc := range []struct {
		off, val byte
	}{{0, 'X'}, {8, 4}, {8, 6}, {9, 2}} {
		bad := append([]byte(nil), blob...)
		bad[tc.off] = tc.val
		if _, err := OpenReaderAt(bytes.NewReader(bad), int64(len(bad)), OpenOptions{}); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("mutation at %d err=%v", tc.off, err)
		}
	}
	// Plain payload tamper is caught by Verify.
	bad := append([]byte(nil), blob...)
	if len(bad) > HeaderSize+64 {
		bad[HeaderSize+10] ^= 0x40
		ab := openBytes(t, bad, OpenOptions{})
		if err := ab.Verify(); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("plain payload tamper verify err=%v", err)
		}
	}
}

func FuzzOpenReaderAt(f *testing.F) {
	dir, err := os.MkdirTemp("", "faw5-fuzz-*")
	if err != nil {
		f.Fatal(err)
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "src")
	if err := os.MkdirAll(src, 0755); err != nil {
		f.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("faw5 fuzz seed payload"), 0644); err != nil {
		f.Fatal(err)
	}
	var buf bytes.Buffer
	opts := DefaultOptions()
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 64, 128, 256
	if _, err := Pack(&buf, []string{src}, opts); err != nil {
		f.Fatal(err)
	}
	f.Add(buf.Bytes())
	f.Add([]byte("FAWUSK\r\n\x05"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		a, err := OpenReaderAt(bytes.NewReader(data), int64(len(data)), OpenOptions{})
		if err != nil {
			return
		}
		_ = a.Verify()
		for _, e := range a.Entries() {
			if e.IsDir {
				continue
			}
			rc, err := a.Open(e.Name)
			if err != nil {
				continue
			}
			_, _ = io.Copy(io.Discard, rc)
			rc.Close()
		}
	})
}

func TestPackErrorsAndShortWriter(t *testing.T) {
	src, _ := makeTree(t)
	if _, err := Pack(nil, []string{src}, DefaultOptions()); err == nil {
		t.Fatal("nil writer accepted")
	}
	if _, err := Pack(io.Discard, []string{src}, Options{ChunkMin: 10, ChunkAvg: 5, ChunkMax: 20}); err == nil {
		t.Fatal("bad chunk options accepted")
	}
	if _, err := Pack(io.Discard, []string{src}, Options{Codec: 99}); err == nil {
		t.Fatal("bad codec accepted")
	}
	if _, err := Pack(io.Discard, []string{filepath.Join(src, "missing")}, DefaultOptions()); err == nil {
		t.Fatal("missing root accepted")
	}
	if _, err := Pack(io.Discard, nil, DefaultOptions()); err != nil {
		t.Fatalf("empty roots pack: %v", err)
	}
	if _, err := OpenReaderAt(nil, 100, OpenOptions{}); err == nil {
		t.Fatal("nil ReaderAt accepted")
	}
	for _, sz := range []int64{-1, 0, 63, 95, 96} {
		if _, err := OpenReaderAt(bytes.NewReader(make([]byte, 200)), sz, OpenOptions{}); err == nil {
			t.Fatalf("invalid size %d accepted", sz)
		}
	}
	// Short/error writers.
	for _, w := range []io.Writer{zeroWriter{}, &failAfter{left: 20}, failErrWriter{}} {
		_, err := Pack(w, []string{src}, DefaultOptions())
		if err == nil {
			t.Fatalf("writer %T accepted", w)
		}
	}
}

type zeroWriter struct{}

func (zeroWriter) Write(p []byte) (int, error) { return 0, nil }

type failAfter struct{ left int }

func (w *failAfter) Write(p []byte) (int, error) {
	if w.left <= 0 {
		return 0, io.ErrClosedPipe
	}
	if len(p) > w.left {
		n := w.left
		w.left = 0
		return n, io.ErrClosedPipe
	}
	w.left -= len(p)
	return len(p), nil
}

type failErrWriter struct{}

func (failErrWriter) Write(p []byte) (int, error) { return 0, errors.New("boom") }

func TestNilAndEmptyArchive(t *testing.T) {
	var a *Archive
	if a.Entries() != nil || a.Stats() != (Stats{}) {
		t.Fatal("nil archive helpers")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(); err == nil {
		t.Fatal("nil verify")
	}
	var buf bytes.Buffer
	st, err := Pack(&buf, nil, DefaultOptions())
	if err != nil || st.Files != 0 || st.Dirs != 0 || st.RawBytes != 0 {
		t.Fatalf("empty pack: %+v %v", st, err)
	}
	empty := openBytes(t, buf.Bytes(), OpenOptions{})
	if err := empty.Verify(); err != nil {
		t.Fatal(err)
	}
	if empty.Stats() != (Stats{}) || len(empty.Entries()) != 0 {
		t.Fatal("empty archive not empty")
	}
	// Encrypted empty archive.
	opts := DefaultOptions()
	opts.Password = []byte("pw")
	buf.Reset()
	if _, err := Pack(&buf, nil, opts); err != nil {
		t.Fatal(err)
	}
	ea := openBytes(t, buf.Bytes(), OpenOptions{Password: []byte("pw")})
	if err := ea.Verify(); err != nil {
		t.Fatal(err)
	}
}

func TestHashOfKnownHeaderLayout(t *testing.T) {
	// Guard the documented 64-byte header and magic/version offsets.
	src := t.TempDir()
	writeTestFile(t, src, "x.txt", []byte("abc"), 0644, time.Unix(100, 0).UTC())
	var buf bytes.Buffer
	if _, err := Pack(&buf, []string{src}, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	if string(b[0:8]) != "FAWUSK\r\n" || b[8] != 5 {
		t.Fatal("magic/version mismatch")
	}
	if binary.LittleEndian.Uint32(b[12:16]) != DefaultChunkMin || binary.LittleEndian.Uint32(b[16:20]) != DefaultChunkAvg || binary.LittleEndian.Uint32(b[20:24]) != DefaultChunkMax {
		t.Fatal("chunk params mismatch")
	}
	if binary.LittleEndian.Uint32(b[24:28]) != 2 || binary.LittleEndian.Uint32(b[28:32]) != 1 {
		t.Fatalf("counts mismatch files=%d chunks=%d", binary.LittleEndian.Uint32(b[24:28]), binary.LittleEndian.Uint32(b[28:32]))
	}
	off := int(binary.LittleEndian.Uint64(b[56:64]))
	meta := b[off : len(b)-TrailerSize]
	h := sha256.New()
	h.Write(b[:HeaderSize])
	h.Write(meta)
	if !bytes.Equal(h.Sum(nil), b[len(b)-TrailerSize:]) {
		t.Fatal("trailer hash mismatch")
	}
}
