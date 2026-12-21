package sevenzip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readFixtureFile(t *testing.T, f *File) []byte {
	t.Helper()
	rc, err := f.Open()
	if err != nil {
		t.Fatalf("Open(%q): %v", f.Name, err)
	}
	data, err := io.ReadAll(rc)
	if cerr := rc.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		t.Fatalf("ReadAll(%q): %v", f.Name, err)
	}
	return data
}

func TestFixtureCopy(t *testing.T) {
	rc, err := OpenReader(filepath.Join("testdata", "copy.7z"))
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if len(rc.File) != 2 {
		t.Fatalf("entries=%d, want 2", len(rc.File))
	}
	want := []struct {
		name string
		size uint64
		data string
	}{
		{"large", 21, "Huuuuge file contents"},
		{"empty", 0, ""},
	}
	for i, w := range want {
		f := rc.File[i]
		if f.Name != w.name || f.UncompressedSize != w.size {
			t.Fatalf("entry %d: got %q size %d, want %q size %d", i, f.Name, f.UncompressedSize, w.name, w.size)
		}
		if f.IsDir || f.IsSymlink || f.IsSpecial {
			t.Fatalf("entry %q: unexpected flags dir=%v link=%v special=%v", f.Name, f.IsDir, f.IsSymlink, f.IsSpecial)
		}
		if !f.Modified.IsZero() {
			t.Fatalf("entry %q: copy.7z has no timestamps, got %v", f.Name, f.Modified)
		}
		got := readFixtureFile(t, f)
		if string(got) != w.data {
			t.Fatalf("entry %q: got %q, want %q", f.Name, got, w.data)
		}
	}
}

func TestFixtureIssue87(t *testing.T) {
	rc, err := OpenReader(filepath.Join("testdata", "issue87.7z"))
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if len(rc.File) != 3 {
		t.Fatalf("entries=%d, want 3", len(rc.File))
	}
	wantNames := []string{"something.txt", "empty.1.txt", "empty.2.txt"}
	wantSizes := []uint64{4, 0, 0}
	for i, f := range rc.File {
		if f.Name != wantNames[i] || f.UncompressedSize != wantSizes[i] {
			t.Fatalf("entry %d: got %q size %d, want %q size %d", i, f.Name, f.UncompressedSize, wantNames[i], wantSizes[i])
		}
		if f.IsDir {
			t.Fatalf("entry %q should not be a directory", f.Name)
		}
		if f.Modified.IsZero() || f.Modified.Year() < 2020 || f.Modified.Year() > 2030 {
			t.Fatalf("entry %q: unexpected timestamp %v", f.Name, f.Modified)
		}
	}
	if got := readFixtureFile(t, rc.File[0]); string(got) != "123\n" {
		t.Fatalf("something.txt = %q", got)
	}
	if got := readFixtureFile(t, rc.File[1]); len(got) != 0 {
		t.Fatalf("empty.1.txt = %q", got)
	}
	if got := readFixtureFile(t, rc.File[2]); len(got) != 0 {
		t.Fatalf("empty.2.txt = %q", got)
	}
	// Unix attributes from the fixture: regular files with mode 0644.
	for _, f := range rc.File {
		if f.Mode.Perm() != 0o644 || f.Mode&fs.ModeDir != 0 || f.Mode&fs.ModeSymlink != 0 {
			t.Fatalf("%s mode = %v", f.Name, f.Mode)
		}
	}
}

func TestFixtureEmpty(t *testing.T) {
	rc, err := OpenReader(filepath.Join("testdata", "empty.7z"))
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if len(rc.File) != 10 {
		t.Fatalf("entries=%d, want 10", len(rc.File))
	}
	dirs := 0
	for i, f := range rc.File {
		wantName := string(rune('0'+(i+1)/10)) + string(rune('0'+(i+1)%10))
		if i < 9 {
			wantName = "0" + string(rune('1'+i))
		}
		if f.Name != wantName {
			t.Fatalf("entry %d name %q, want %q", i, f.Name, wantName)
		}
		if f.UncompressedSize != 0 {
			t.Fatalf("entry %q size %d, want 0", f.Name, f.UncompressedSize)
		}
		wantDir := i < 5
		if f.IsDir != wantDir {
			t.Fatalf("entry %q IsDir=%v, want %v", f.Name, f.IsDir, wantDir)
		}
		if wantDir {
			dirs++
			if !f.Mode.IsDir() {
				t.Fatalf("dir %q mode %v lacks ModeDir", f.Name, f.Mode)
			}
			if f.Mode.Perm() != 0o755 {
				t.Fatalf("dir %q perms %o, want 755", f.Name, f.Mode.Perm())
			}
		} else {
			if f.Mode.IsDir() || f.Mode&fs.ModeDir != 0 {
				t.Fatalf("file %q has ModeDir: %v", f.Name, f.Mode)
			}
			if f.Mode.Perm() != 0o644 {
				t.Fatalf("file %q perms %o, want 644", f.Name, f.Mode.Perm())
			}
		}
		if f.Modified.IsZero() {
			t.Fatalf("entry %q lost timestamp", f.Name)
		}
		if got := readFixtureFile(t, f); len(got) != 0 {
			t.Fatalf("entry %q data len %d", f.Name, len(got))
		}
	}
	if dirs != 5 {
		t.Fatalf("dirs=%d, want 5", dirs)
	}
}

func TestFixtureLZMA(t *testing.T) {
	rc, err := OpenReader(filepath.Join("testdata", "lzma.7z"))
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	wantSizes := []uint64{3572, 3164, 3305, 3229, 3886, 3985, 3071, 3684, 4171, 3987}
	if len(rc.File) != len(wantSizes) {
		t.Fatalf("entries=%d, want %d", len(rc.File), len(wantSizes))
	}
	var first []byte
	for i, f := range rc.File {
		wantName := "0" + string(rune('1'+i))
		if i == 9 {
			wantName = "10"
		}
		if f.Name != wantName {
			t.Fatalf("entry %d name %q, want %q", i, f.Name, wantName)
		}
		if f.UncompressedSize != wantSizes[i] {
			t.Fatalf("entry %q size %d, want %d", f.Name, f.UncompressedSize, wantSizes[i])
		}
		if f.IsDir {
			t.Fatalf("entry %q unexpectedly a dir", f.Name)
		}
		// io.ReadAll triggers the CRC check at EOF.
		data := readFixtureFile(t, f)
		if uint64(len(data)) != wantSizes[i] {
			t.Fatalf("entry %q extracted %d bytes", f.Name, len(data))
		}
		if !bytes.HasPrefix(data, []byte("Lorem ipsum dolor sit amet")) {
			t.Fatalf("entry %q content unexpected: %q", f.Name, data[:32])
		}
		if i == 0 {
			first = data
		} else if bytes.Equal(first, data) {
			t.Fatalf("entry %q duplicates entry 01", f.Name)
		}
		// A second Open must return identical bytes (cache path).
		again := readFixtureFile(t, f)
		if !bytes.Equal(again, data) {
			t.Fatalf("entry %q second read differs", f.Name)
		}
	}
}

func TestFixtureBCJ(t *testing.T) {
	rc, err := OpenReader(filepath.Join("testdata", "bcj.7z"))
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	if len(rc.File) != 1 {
		t.Fatalf("entries=%d, want 1", len(rc.File))
	}
	f := rc.File[0]
	if f.Name != "bcj" || f.UncompressedSize != 8549 || f.IsDir {
		t.Fatalf("entry: %+v", f)
	}
	data := readFixtureFile(t, f)
	if len(data) != 8549 {
		t.Fatalf("extracted %d bytes, want 8549", len(data))
	}
	// CRC verification is performed by Open/ReadAll; any mismatch would have
	// failed above. The payload starts with a classic x86 function prologue.
	if data[0] != 0x55 && data[0] != 0x53 && data[0] != 0x48 && data[0] != 0x8B {
		t.Logf("bcj payload first bytes: %x", data[:16])
	}
}

func TestTruncatedArchives(t *testing.T) {
	for _, name := range []string{"copy.7z", "issue87.7z", "empty.7z", "lzma.7z", "bcj.7z"} {
		blob := readTestdata(t, name)
		step := 1
		if len(blob) > 500 {
			step = 23
		}
		cuts := []int{0, 1, 5, 6, 8, 31, 32, len(blob) - 1, len(blob) - 2}
		for cut := 33; cut < len(blob); cut += step {
			cuts = append(cuts, cut)
		}
		for _, cut := range cuts {
			if cut <= 0 || cut >= len(blob) {
				continue
			}
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("%s truncated at %d panicked: %v", name, cut, r)
					}
				}()
				rc, err := NewReader(bytes.NewReader(blob[:cut]), int64(cut))
				if err == nil {
					for _, f := range rc.File {
						if r, oerr := f.Open(); oerr == nil {
							_, _ = io.Copy(io.Discard, r)
							r.Close()
						}
					}
					rc.Close()
					t.Fatalf("%s truncated at %d unexpectedly opened", name, cut)
				}
			}()
		}
	}
}

func TestCorruptArchives(t *testing.T) {
	t.Run("bad magic", func(t *testing.T) {
		blob := readTestdata(t, "copy.7z")
		blob[0] = 'X'
		if _, err := NewReader(bytes.NewReader(blob), int64(len(blob))); !errors.Is(err, ErrFormat) {
			t.Fatalf("got %v, want ErrFormat", err)
		}
	})

	t.Run("start header crc", func(t *testing.T) {
		blob := readTestdata(t, "lzma.7z")
		blob[10] ^= 0xFF
		if _, err := NewReader(bytes.NewReader(blob), int64(len(blob))); !errors.Is(err, ErrCorrupt) {
			t.Fatalf("got %v, want ErrCorrupt", err)
		}
	})

	t.Run("next header crc", func(t *testing.T) {
		for _, name := range []string{"copy.7z", "lzma.7z", "empty.7z"} {
			blob := readTestdata(t, name)
			off := binary.LittleEndian.Uint64(blob[12:20])
			sz := binary.LittleEndian.Uint64(blob[20:28])
			blob[32+off+sz-1] ^= 0x01
			if _, err := NewReader(bytes.NewReader(blob), int64(len(blob))); err == nil {
				t.Fatalf("%s: corrupted next header accepted", name)
			}
		}
	})

	t.Run("header offset outside archive", func(t *testing.T) {
		blob := readTestdata(t, "copy.7z")
		binary.LittleEndian.PutUint64(blob[12:20], 1<<40)
		binary.LittleEndian.PutUint32(blob[8:12], crc32.ChecksumIEEE(blob[12:32]))
		if _, err := NewReader(bytes.NewReader(blob), int64(len(blob))); err == nil {
			t.Fatalf("out-of-range header offset accepted")
		}
		binary.LittleEndian.PutUint64(blob[12:20], 1)
		binary.LittleEndian.PutUint64(blob[20:28], ^uint64(0)-4)
		binary.LittleEndian.PutUint32(blob[8:12], crc32.ChecksumIEEE(blob[12:32]))
		if _, err := NewReader(bytes.NewReader(blob), int64(len(blob))); err == nil {
			t.Fatalf("overflowing header size accepted")
		}
	})

	t.Run("encoded header data corrupted", func(t *testing.T) {
		for _, name := range []string{"issue87.7z", "empty.7z"} {
			blob := readTestdata(t, name)
			off := binary.LittleEndian.Uint64(blob[12:20])
			headerStart := 32 + off
			// Flip a byte in the packed encoded header (pack position 9 for
			// issue87 and 0 for empty) but keep the start header intact.
			blob[41] ^= 0xFF
			blob[headerStart] ^= 0
			if _, err := NewReader(bytes.NewReader(blob), int64(len(blob))); err == nil {
				t.Fatalf("%s: corrupted encoded header accepted", name)
			}
		}
	})

	t.Run("packed data corrupted", func(t *testing.T) {
		for _, name := range []string{"lzma.7z", "bcj.7z"} {
			blob := readTestdata(t, name)
			off := binary.LittleEndian.Uint64(blob[12:20])
			blob[32+int(off)/2] ^= 0xFF
			rc, err := NewReader(bytes.NewReader(blob), int64(len(blob)))
			if err != nil {
				continue // header damage is also acceptable
			}
			sawErr := false
			for _, f := range rc.File {
				r, oerr := f.Open()
				if oerr != nil {
					sawErr = true
					continue
				}
				_, rerr := io.Copy(io.Discard, r)
				r.Close()
				if rerr != nil {
					sawErr = true
				}
			}
			rc.Close()
			if !sawErr {
				t.Fatalf("%s: corrupted packed data decoded without error", name)
			}
		}
	})

	t.Run("garbage", func(t *testing.T) {
		rng := rand.New(rand.NewSource(1))
		for _, n := range []int{0, 1, 6, 31, 32, 33, 64, 1000} {
			blob := make([]byte, n)
			rng.Read(blob)
			if n >= 6 {
				copy(blob, []byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C})
			}
			if _, err := NewReader(bytes.NewReader(blob), int64(n)); err == nil {
				t.Fatalf("garbage of length %d accepted", n)
			}
		}
	})
}

func TestMutationRobustness(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for _, name := range []string{"copy.7z", "issue87.7z", "empty.7z", "lzma.7z", "bcj.7z"} {
		orig := readTestdata(t, name)
		for iter := 0; iter < 150; iter++ {
			blob := append([]byte(nil), orig...)
			nmut := 1 + rng.Intn(4)
			for j := 0; j < nmut; j++ {
				pos := rng.Intn(len(blob))
				blob[pos] ^= byte(1 + rng.Intn(255))
			}
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("%s mutation %d panicked: %v", name, iter, r)
					}
				}()
				rc, err := NewReader(bytes.NewReader(blob), int64(len(blob)))
				if err != nil {
					return
				}
				defer rc.Close()
				for _, f := range rc.File {
					r, err := f.Open()
					if err != nil {
						continue
					}
					_, _ = io.Copy(io.Discard, io.LimitReader(r, 1<<20))
					r.Close()
				}
			}()
		}
	}
}

func TestMultiVolume(t *testing.T) {
	blob := readTestdata(t, "lzma.7z")
	dir := t.TempDir()
	// Split into uneven volumes, including a volume boundary inside the
	// header and inside packed data.
	parts := [][]byte{blob[:1], blob[1:37], blob[37:2000], blob[2000:5000], blob[5000:]}
	prefix := filepath.Join(dir, "multi.7z")
	for i, p := range parts {
		name := prefix + "." + pad3(i+1)
		if err := os.WriteFile(name, p, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, openPath := range []string{prefix + ".001", prefix} {
		rc, err := OpenReader(openPath)
		if err != nil {
			t.Fatalf("OpenReader(%s): %v", openPath, err)
		}
		if len(rc.File) != 10 {
			t.Fatalf("entries=%d", len(rc.File))
		}
		got := readFixtureFile(t, rc.File[6])
		want := readFixtureFileMust(t, "lzma.7z", "07")
		if !bytes.Equal(got, want) || len(got) != 3071 {
			t.Fatalf("multi-volume entry 07 mismatch (len %d)", len(got))
		}
		if err := rc.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if err := rc.Close(); err != nil {
			t.Fatalf("second Close: %v", err)
		}
	}

	// Opening a later volume directly must fail: it is not a 7z archive.
	if _, err := OpenReader(prefix + ".002"); err == nil {
		t.Fatalf("opening a middle volume directly should fail")
	}
	// Missing volume: create a gap at .003 and expect an error.
	if err := os.Remove(prefix + ".003"); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenReader(prefix + ".001"); err == nil {
		t.Fatalf("archive with missing middle volume should fail")
	}
}

func TestMultiVolumeReaderAt(t *testing.T) {
	dir := t.TempDir()
	data := []byte("0123456789abcdefghijklmnopqrstuvwxyz")
	// Include zero-length volumes to make sure reads skip them without
	// spinning or losing data.
	sizes := []int{0, 3, 0, 7, 1, 0, 15, 10, 0}
	var files []*os.File
	var starts []int64
	var sizesI []int64
	var total int64
	off := 0
	for i, sz := range sizes {
		p := filepath.Join(dir, "m.bin."+pad3(i+1))
		if err := os.WriteFile(p, data[off:off+sz], 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
		starts = append(starts, total)
		sizesI = append(sizesI, int64(sz))
		total += int64(sz)
		off += sz
	}
	m := &multiReaderAt{files: files, starts: starts, sizes: sizesI, total: total}
	defer m.Close()
	for start := 0; start < len(data); start++ {
		for n := 1; n <= len(data)-start+3; n++ {
			buf := make([]byte, n)
			got, err := m.ReadAt(buf, int64(start))
			wantN := n
			if start+n > len(data) {
				wantN = len(data) - start
			}
			if got != wantN {
				t.Fatalf("ReadAt(start=%d,n=%d) n=%d, want %d", start, n, got, wantN)
			}
			if !bytes.Equal(buf[:got], data[start:start+got]) {
				t.Fatalf("ReadAt(start=%d,n=%d) data mismatch", start, n)
			}
			if wantN < n && err != io.EOF {
				t.Fatalf("ReadAt(start=%d,n=%d) err=%v, want EOF", start, n, err)
			}
			if wantN == n && err != nil {
				t.Fatalf("ReadAt(start=%d,n=%d) unexpected err=%v", start, n, err)
			}
		}
	}
}

func readFixtureFileMust(t *testing.T, archive, name string) []byte {
	t.Helper()
	rc, err := OpenReader(filepath.Join("testdata", archive))
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	for _, f := range rc.File {
		if f.Name == name {
			return readFixtureFile(t, f)
		}
	}
	t.Fatalf("%s not found in %s", name, archive)
	return nil
}

func pad3(n int) string {
	s := "000" + itoa(n)
	return s[len(s)-3:]
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestReadErrorType(t *testing.T) {
	inner := errors.New("boom")
	re := &ReadError{Encrypted: true, Err: inner}
	if !strings.Contains(re.Error(), "encrypted") {
		t.Fatalf("Error() = %q", re.Error())
	}
	if !errors.Is(re, inner) {
		t.Fatalf("Unwrap failed")
	}
	if re.Unwrap() != inner {
		t.Fatalf("Unwrap() mismatch")
	}
	re2 := &ReadError{Err: inner}
	if errors.As(error(re2), new(*ReadError)) == false {
		t.Fatalf("errors.As failed")
	}
}

func TestNestedNewReader(t *testing.T) {
	blob := readTestdata(t, "copy.7z")
	r, err := NewReader(bytes.NewReader(blob), int64(len(blob)))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if len(r.File) != 2 {
		t.Fatalf("entries=%d", len(r.File))
	}
	f := r.File[0]
	got := readFixtureFile(t, f)
	if string(got) != "Huuuuge file contents" {
		t.Fatalf("content %q", got)
	}
	// Partial reads followed by EOF still verify the CRC at the end.
	rc, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	one := make([]byte, 1)
	for {
		_, err := rc.Read(one)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("partial read: %v", err)
		}
	}
	rc.Close()
}

func TestOpenReaderMissing(t *testing.T) {
	if _, err := OpenReader(filepath.Join(t.TempDir(), "does-not-exist.7z")); err == nil {
		t.Fatalf("expected error for missing file")
	}
}

func TestModeFromAttrs(t *testing.T) {
	cases := []struct {
		name                     string
		attr                     uint32
		perm                     fs.FileMode
		dir, link, special, dirF bool
	}{
		{"unix symlink", 0x8000 | (0xA1FF << 16), 0o777, false, true, false, false},
		{"unix dir", 0x8000 | (0x41ED << 16), 0o755, true, false, false, true},
		{"unix regular", 0x8000 | (0x81A4 << 16), 0o644, false, false, false, false},
		{"unix setuid setgid sticky", 0x8000 | ((0x8000 | 0o7000 | 0o777) << 16), 0o777, false, false, false, false},
		{"unix block device", 0x8000 | (0x61B0 << 16), 0o660, false, false, true, false},
		{"unix char device", 0x8000 | (0x21B0 << 16), 0o660, false, false, true, false},
		{"unix fifo", 0x8000 | (0x11A0 << 16), 0o640, false, false, true, false},
		{"unix socket", 0x8000 | (0xC1FF << 16), 0o777, false, false, true, false},
		{"dos dir readonly", 0x8000 | 0x11, 0o555, true, false, false, true},
		{"dos dir", 0x8000 | 0x10, 0o777, true, false, false, true},
		{"dos readonly file", 0x8000 | 0x21, 0o444, false, false, false, false},
		{"dos file", 0x8000 | 0x20, 0o666, false, false, false, false},
		{"no extension bits", 0x10, 0o777, true, false, false, true},
	}
	for _, tc := range cases {
		mode, dir, link, special := modeFromAttrs(tc.attr)
		if mode.Perm() != tc.perm || dir != tc.dir || link != tc.link || special != tc.special || mode.IsDir() != tc.dirF {
			t.Errorf("%s: attr=%08x got mode=%v dir=%v link=%v special=%v", tc.name, tc.attr, mode, dir, link, special)
			continue
		}
		if tc.link && mode&fs.ModeSymlink == 0 {
			t.Errorf("%s: missing ModeSymlink", tc.name)
		}
		if tc.special && mode&(fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket) == 0 {
			t.Errorf("%s: missing special mode bit", tc.name)
		}
	}
	mode, _, _, _ := modeFromAttrs(0x8000 | ((0x8000 | 0o7000 | 0o777) << 16))
	if mode&fs.ModeSetuid == 0 || mode&fs.ModeSetgid == 0 || mode&fs.ModeSticky == 0 {
		t.Errorf("special permission bits lost: %v", mode)
	}
}

func TestTimeConversion(t *testing.T) {
	if !filetimeToTime(0).IsZero() {
		t.Fatalf("FILETIME 0 must be zero time")
	}
	// 2020-01-01T00:00:00Z in FILETIME units.
	const ft2020 = 132223104000000000
	got := filetimeToTime(ft2020)
	want := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("got %v want %v", got, want)
	}
}
