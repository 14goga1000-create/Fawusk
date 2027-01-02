package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"engine/v2/faw5"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFAW5Roundtrip(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	files := map[string][]byte{
		"a.txt":     []byte("привет FAW 5\n"),
		"sub/b.bin": bytes.Repeat([]byte{0, 1, 2, 3, 255}, 500),
		"empty.txt": {},
	}
	var total int64
	for rel, data := range files {
		writeTestFile(t, filepath.Join(src, filepath.FromSlash(rel)), data)
		total += int64(len(data))
	}
	if err := os.MkdirAll(filepath.Join(src, "emptydir"), 0o755); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(tmp, "out.faw")

	code, out, errOut := runCLI(t, "pack", src, "-o", archive)
	if code != 0 {
		t.Fatalf("pack code=%d stderr=%s", code, errOut)
	}
	if !strings.Contains(out, "Готово:") {
		t.Fatalf("pack stdout=%q", out)
	}
	raw, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 12 {
		t.Fatalf("archive too small: %d", len(raw))
	}
	if string(raw[:8]) != "FAWUSK\r\n" || raw[8] != 5 {
		t.Fatalf("bad FAW5 header: % x", raw[:12])
	}
	if raw[10] != byte(faw5.CodecAuto) || raw[11] != byte(faw5.LevelFast) {
		t.Fatalf("expected fast/auto header, got codec=%d level=%d", raw[10], raw[11])
	}
	if f, err := detectFormatFile(archive); err != nil || f != formatFAW5 {
		t.Fatalf("detectFormatFile=%v err=%v", f, err)
	}

	code, out, errOut = runCLI(t, "list", archive)
	if code != 0 {
		t.Fatalf("list code=%d stderr=%s", code, errOut)
	}
	for _, want := range []string{"src/a.txt", "src/sub/b.bin", "src/empty.txt", "<DIR>  src/", "<DIR>  src/sub/", "<DIR>  src/emptydir/"} {
		if !strings.Contains(out, want) {
			t.Fatalf("list missing %q in:\n%s", want, out)
		}
	}

	code, out, errOut = runCLI(t, "verify", archive)
	if code != 0 {
		t.Fatalf("verify code=%d stderr=%s", code, errOut)
	}
	wantVerify := fmt.Sprintf("OK FAW 5: файлов 3, папок 3, байт %d\n", total)
	if out != wantVerify {
		t.Fatalf("verify stdout=%q want %q", out, wantVerify)
	}

	dest := filepath.Join(tmp, "unpacked")
	code, _, errOut = runCLI(t, "unpack", archive, "-d", dest)
	if code != 0 {
		t.Fatalf("unpack code=%d stderr=%s", code, errOut)
	}
	for rel, want := range files {
		got, err := os.ReadFile(filepath.Join(dest, "src", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("file %s mismatch", rel)
		}
	}
	if info, err := os.Stat(filepath.Join(dest, "src", "emptydir")); err != nil || !info.IsDir() {
		t.Fatalf("emptydir not extracted: %v", err)
	}
}

func TestFAW5Password(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	writeTestFile(t, filepath.Join(src, "secret.txt"), []byte("секретные данные"))
	archive := filepath.Join(tmp, "secret.faw")

	code, _, errOut := runCLI(t, "pack", "--password", "секрет", "-o", archive, src)
	if code != 0 {
		t.Fatalf("pack code=%d stderr=%s", code, errOut)
	}

	code, _, errOut = runCLI(t, "verify", archive)
	if code != 1 || !strings.Contains(errOut, "требуется пароль") {
		t.Fatalf("verify no password code=%d stderr=%q", code, errOut)
	}
	code, _, errOut = runCLI(t, "verify", archive, "--password", "неверный")
	if code != 1 || !strings.Contains(errOut, "неверный пароль") {
		t.Fatalf("verify wrong password code=%d stderr=%q", code, errOut)
	}
	code, out, errOut := runCLI(t, "verify", archive, "--password=секрет")
	if code != 0 || !strings.Contains(out, "OK FAW 5:") {
		t.Fatalf("verify right password code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	code, _, errOut = runCLI(t, "list", archive, "--password", "секрет")
	if code != 0 {
		t.Fatalf("list encrypted code=%d stderr=%s", code, errOut)
	}
	code, _, _ = runCLI(t, "list", archive)
	if code != 1 {
		t.Fatalf("list without password code=%d", code)
	}

	destBad := filepath.Join(tmp, "bad-dest")
	code, _, errOut = runCLI(t, "unpack", archive, "--password", "неверный", "-d", destBad)
	if code != 1 || !strings.Contains(errOut, "неверный пароль") {
		t.Fatalf("unpack wrong password code=%d stderr=%q", code, errOut)
	}
	if _, err := os.Lstat(destBad); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("dest created after wrong password: %v", err)
	}

	dest := filepath.Join(tmp, "dest")
	code, _, errOut = runCLI(t, "unpack", "--password", "секрет", archive, "-d", dest)
	if code != 0 {
		t.Fatalf("unpack code=%d stderr=%s", code, errOut)
	}
	got, err := os.ReadFile(filepath.Join(dest, "src", "secret.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "секретные данные" {
		t.Fatalf("decrypted content=%q", got)
	}
}

func TestZIPRoundtripFast(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	bigData := bytes.Repeat([]byte("ABCDEFGH"), 2048)
	files := map[string][]byte{
		"big.txt":      bigData,
		"sub/data.bin": bytes.Repeat([]byte{9, 8, 7, 6, 5}, 60),
		"empty.txt":    {},
	}
	var total int64
	for rel, data := range files {
		writeTestFile(t, filepath.Join(src, filepath.FromSlash(rel)), data)
		total += int64(len(data))
	}
	if err := os.MkdirAll(filepath.Join(src, "emptydir"), 0o755); err != nil {
		t.Fatal(err)
	}
	wantTime := time.Date(2024, 3, 4, 5, 6, 8, 0, time.Local)
	if err := os.Chtimes(filepath.Join(src, "big.txt"), wantTime, wantTime); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(tmp, "out.zip")

	code, out, errOut := runCLI(t, "pack", src, "-o", archive, "--format", "zip")
	if code != 0 {
		t.Fatalf("pack code=%d stderr=%s", code, errOut)
	}
	if !strings.Contains(out, "Готово:") || !strings.Contains(out, "BestSpeed") {
		t.Fatalf("pack stdout=%q", out)
	}
	if f, err := detectFormatFile(archive); err != nil || f != formatZIP {
		t.Fatalf("detectFormatFile=%v err=%v", f, err)
	}
	zr, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	seen := map[string]*zip.File{}
	for _, f := range zr.File {
		seen[f.Name] = f
	}
	for _, want := range []string{"src/", "src/sub/", "src/emptydir/", "src/big.txt", "src/empty.txt", "src/sub/data.bin"} {
		if _, ok := seen[want]; !ok {
			t.Fatalf("zip missing entry %q", want)
		}
	}
	for name, f := range seen {
		if strings.HasSuffix(name, "/") {
			continue
		}
		if f.Method != zip.Deflate {
			t.Fatalf("entry %s method=%d want Deflate", name, f.Method)
		}
	}
	if big, ok := seen["src/big.txt"]; !ok || big.CompressedSize64 >= big.UncompressedSize64 {
		t.Fatalf("big.txt not compressed: %+v", big)
	}

	code, out, errOut = runCLI(t, "list", archive)
	if code != 0 {
		t.Fatalf("list code=%d stderr=%s", code, errOut)
	}
	for _, want := range []string{"src/big.txt", "src/sub/data.bin", "<DIR>  src/sub/", fmt.Sprintf("%12d", len(bigData))} {
		if !strings.Contains(out, want) {
			t.Fatalf("list missing %q in:\n%s", want, out)
		}
	}

	code, out, errOut = runCLI(t, "verify", archive)
	if code != 0 {
		t.Fatalf("verify code=%d stderr=%s", code, errOut)
	}
	wantVerify := fmt.Sprintf("OK ZIP: файлов 3, папок 3, байт %d\n", total)
	if out != wantVerify {
		t.Fatalf("verify stdout=%q want %q", out, wantVerify)
	}

	dest := filepath.Join(tmp, "unpacked")
	code, _, errOut = runCLI(t, "unpack", archive, "-d", dest)
	if code != 0 {
		t.Fatalf("unpack code=%d stderr=%s", code, errOut)
	}
	for rel, want := range files {
		got, err := os.ReadFile(filepath.Join(dest, "src", filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("file %s mismatch", rel)
		}
	}
	if info, err := os.Stat(filepath.Join(dest, "src", "emptydir")); err != nil || !info.IsDir() {
		t.Fatalf("emptydir not extracted: %v", err)
	}
	info, err := os.Stat(filepath.Join(dest, "src", "big.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if diff := info.ModTime().Sub(wantTime); diff < -3*time.Second || diff > 3*time.Second {
		t.Fatalf("mtime not preserved: got %v want %v", info.ModTime(), wantTime)
	}
}

func TestPackRejectionsAndUsage(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src.txt")
	writeTestFile(t, src, []byte("data"))

	existing := filepath.Join(tmp, "exists.faw")
	writeTestFile(t, existing, []byte("keep"))
	code, _, errOut := runCLI(t, "pack", "-o", existing, src)
	if code != 1 || !strings.Contains(errOut, "уже существует") {
		t.Fatalf("overwrite faw code=%d stderr=%q", code, errOut)
	}
	if got, _ := os.ReadFile(existing); string(got) != "keep" {
		t.Fatalf("existing file overwritten: %q", got)
	}
	existingZip := filepath.Join(tmp, "exists.zip")
	writeTestFile(t, existingZip, []byte("keepzip"))
	code, _, _ = runCLI(t, "pack", "-o", existingZip, src)
	if code != 1 {
		t.Fatalf("overwrite zip code=%d", code)
	}
	if got, _ := os.ReadFile(existingZip); string(got) != "keepzip" {
		t.Fatalf("existing zip overwritten: %q", got)
	}

	badCases := [][]string{
		{"pack", "--format", "zip", "-o", filepath.Join(tmp, "bad1.faw"), src},
		{"pack", "--format", "faw5", "-o", filepath.Join(tmp, "bad2.zip"), src},
		{"pack", "-o", filepath.Join(tmp, "bad3.txt"), src},
		{"pack", "--format", "rar", "-o", filepath.Join(tmp, "bad4.faw"), src},
		{"pack", "--password", "pw", "-o", filepath.Join(tmp, "bad5.zip"), src},
		{"pack", "--format", "zip", "--password", "pw", "-o", filepath.Join(tmp, "bad6.zip"), src},
		{"pack", "-o", filepath.Join(tmp, "bad7.faw")},
		{"pack", src},
		{"pack", "--bogus", "-o", filepath.Join(tmp, "bad8.faw"), src},
		{"pack", "--password", "", "-o", filepath.Join(tmp, "bad9.faw"), src},
		{"unpack"},
		{"unpack", existing, "-d", filepath.Join(tmp, "d1"), "-d", filepath.Join(tmp, "d2"), "extra"},
		{"list"},
		{"verify"},
		{"unknown"},
		{"pack", "--format", "zip", "-o", filepath.Join(tmp, "bad10.faw")},
		{"pack", "--format=zip", "-o", filepath.Join(tmp, "bad11.faw"), src},
	}
	for _, args := range badCases {
		code, _, errOut := runCLI(t, args...)
		if code != 2 {
			t.Fatalf("args %v code=%d want 2 stderr=%q", args, code, errOut)
		}
		if !strings.Contains(errOut, "ошибка:") {
			t.Fatalf("args %v missing error text: %q", args, errOut)
		}
	}
	for _, name := range []string{"bad1.faw", "bad2.zip", "bad3.txt", "bad4.faw", "bad5.zip", "bad6.zip", "bad7.faw", "bad8.faw", "bad9.faw", "bad11.faw"} {
		if _, err := os.Lstat(filepath.Join(tmp, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("failed pack created %s", name)
		}
	}

	// Successful pack to verify ZIP+password is usage and existing dest is rejected.
	goodFaw := filepath.Join(tmp, "good.faw")
	code, _, errOut = runCLI(t, "pack", "-o", goodFaw, src)
	if code != 0 {
		t.Fatalf("pack good code=%d stderr=%s", code, errOut)
	}
	destExists := filepath.Join(tmp, "dest-exists")
	if err := os.MkdirAll(destExists, 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(destExists, "keep.txt")
	writeTestFile(t, sentinel, []byte("keep"))
	code, _, errOut = runCLI(t, "unpack", goodFaw, "-d", destExists)
	if code != 1 || !strings.Contains(errOut, "уже существует") {
		t.Fatalf("unpack existing dest code=%d stderr=%q", code, errOut)
	}
	if got, _ := os.ReadFile(sentinel); string(got) != "keep" {
		t.Fatalf("existing dest changed: %q", got)
	}

	// Missing input file is a runtime error, not usage.
	code, _, errOut = runCLI(t, "pack", "-o", filepath.Join(tmp, "missing.faw"), filepath.Join(tmp, "nope.txt"))
	if code != 1 || !strings.Contains(errOut, "ошибка:") {
		t.Fatalf("pack missing input code=%d stderr=%q", code, errOut)
	}
	if _, err := os.Lstat(filepath.Join(tmp, "missing.faw")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing.faw created")
	}
	// No temp leftovers next to outputs.
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

func makeOneEntryZip(t *testing.T, path, name string, body []byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestZIPSafeExtractionRejectsUnsafe(t *testing.T) {
	tmp := t.TempDir()
	badNames := []string{
		"../evil.txt",
		"..\\evil.txt",
		"/abs.txt",
		"C:/evil.txt",
		"C:\\evil.txt",
		"a/../../evil.txt",
		"a/./b.txt",
		"a//b.txt",
		".",
		"..",
		"foo/..",
		"CON",
		"a/b:stream",
		"trail. ",
		"bad\x01name",
	}
	for i, name := range badNames {
		zipPath := filepath.Join(tmp, fmt.Sprintf("bad%d.zip", i))
		makeOneEntryZip(t, zipPath, name, []byte("evil"))
		dest := filepath.Join(tmp, fmt.Sprintf("dest%d", i))
		code, _, errOut := runCLI(t, "unpack", zipPath, "-d", dest)
		if code != 1 {
			t.Fatalf("name %q accepted: code=%d stderr=%q", name, code, errOut)
		}
		if !strings.Contains(errOut, "ошибка:") {
			t.Fatalf("name %q missing error: %q", name, errOut)
		}
		if _, err := os.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("name %q created dest", name)
		}
	}
	if _, err := os.Lstat(filepath.Join(tmp, "evil.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("traversal wrote outside dest")
	}

	special := []struct {
		name string
		mode os.FileMode
	}{
		{"link", os.ModeSymlink | 0o777},
		{"dev", os.ModeDevice | 0o600},
		{"sock", os.ModeSocket | 0o600},
		{"pipe", os.ModeNamedPipe | 0o600},
	}
	for i, tc := range special {
		zipPath := filepath.Join(tmp, fmt.Sprintf("special%d.zip", i))
		f, err := os.Create(zipPath)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		hdr := &zip.FileHeader{Name: tc.name, Method: zip.Store}
		hdr.SetMode(tc.mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("../outside")); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(tmp, fmt.Sprintf("special-dest%d", i))
		code, _, errOut := runCLI(t, "unpack", zipPath, "-d", dest)
		if code != 1 {
			t.Fatalf("special %s accepted: code=%d stderr=%q", tc.name, code, errOut)
		}
		if _, err := os.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("special %s created dest", tc.name)
		}
	}

	// Good entry before a bad one: validation rejects before writing anything.
	mixed := filepath.Join(tmp, "mixed.zip")
	f, err := os.Create(mixed)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, name := range []string{"good.txt", "../evil.txt"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("data")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	mixedDest := filepath.Join(tmp, "mixed-dest")
	code, _, errOut := runCLI(t, "unpack", mixed, "-d", mixedDest)
	if code != 1 {
		t.Fatalf("mixed zip code=%d stderr=%q", code, errOut)
	}
	if _, err := os.Lstat(mixedDest); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("mixed zip created dest")
	}

	// Duplicate entries rejected deterministically.
	dup := filepath.Join(tmp, "dup.zip")
	f, err = os.Create(dup)
	if err != nil {
		t.Fatal(err)
	}
	zw = zip.NewWriter(f)
	for i := 0; i < 2; i++ {
		w, err := zw.Create("dup.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(fmt.Sprintf("copy-%d", i))); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	dupDest := filepath.Join(tmp, "dup-dest")
	code, _, _ = runCLI(t, "unpack", dup, "-d", dupDest)
	if code != 1 {
		t.Fatalf("duplicate zip code=%d", code)
	}
	if _, err := os.Lstat(dupDest); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("duplicate zip created dest")
	}
}

func TestDetectFormatByMagicAndDefaultDest(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	writeTestFile(t, filepath.Join(src, "hello.txt"), []byte("hello magic"))
	fawPath := filepath.Join(tmp, "a.faw")
	zipPath := filepath.Join(tmp, "b.zip")
	if code, _, errOut := runCLI(t, "pack", "-o", fawPath, src); code != 0 {
		t.Fatalf("pack faw code=%d stderr=%s", code, errOut)
	}
	if code, _, errOut := runCLI(t, "pack", "-o", zipPath, src); code != 0 {
		t.Fatalf("pack zip code=%d stderr=%s", code, errOut)
	}
	fawBytes, err := os.ReadFile(fawPath)
	if err != nil {
		t.Fatal(err)
	}
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(zipBytes, []byte{'P', 'K', 3, 4}) {
		t.Fatalf("zip magic missing: % x", zipBytes[:4])
	}
	fawNeutral := filepath.Join(tmp, "faw-archive.bin")
	zipNeutral := filepath.Join(tmp, "zip-archive.dat")
	writeTestFile(t, fawNeutral, fawBytes)
	writeTestFile(t, zipNeutral, zipBytes)
	if f, err := detectFormatFile(fawNeutral); err != nil || f != formatFAW5 {
		t.Fatalf("neutral faw detect=%v err=%v", f, err)
	}
	if f, err := detectFormatFile(zipNeutral); err != nil || f != formatZIP {
		t.Fatalf("neutral zip detect=%v err=%v", f, err)
	}
	for _, p := range []string{fawNeutral, zipNeutral} {
		code, out, errOut := runCLI(t, "list", p)
		if code != 0 || !strings.Contains(out, "src/hello.txt") {
			t.Fatalf("list %s code=%d out=%q stderr=%q", p, code, out, errOut)
		}
		code, out, errOut = runCLI(t, "verify", p)
		if code != 0 || !strings.Contains(out, "OK ") {
			t.Fatalf("verify %s code=%d out=%q stderr=%q", p, code, out, errOut)
		}
	}

	bad := filepath.Join(tmp, "bad.bin")
	writeTestFile(t, bad, []byte("not an archive"))
	if _, err := detectFormatFile(bad); err == nil || !strings.Contains(err.Error(), "неизвестный формат") {
		t.Fatalf("bad detect err=%v", err)
	}
	empty := filepath.Join(tmp, "empty.bin")
	writeTestFile(t, empty, nil)
	if _, err := detectFormatFile(empty); err == nil {
		t.Fatalf("empty file detected as archive")
	}
	v4 := filepath.Join(tmp, "v4.faw")
	v4bytes := append([]byte("FAWUSK\r\n\x04"), make([]byte, 80)...)
	writeTestFile(t, v4, v4bytes)
	if _, err := detectFormatFile(v4); err == nil || !strings.Contains(err.Error(), "версия") {
		t.Fatalf("v4 detect err=%v", err)
	}
	code, _, errOut := runCLI(t, "list", v4)
	if code != 1 || !strings.Contains(errOut, "версия") {
		t.Fatalf("list v4 code=%d stderr=%q", code, errOut)
	}
	code, _, _ = runCLI(t, "unpack", bad, "-d", filepath.Join(tmp, "bad-dest"))
	if code != 1 {
		t.Fatalf("unpack unknown format code=%d", code)
	}
	// ZIP entries accept a password flag (read-only decryption; ignored for plain entries).
	for i, args := range [][]string{
		{"list", zipNeutral, "--password", "x"},
		{"verify", zipNeutral, "--password", "x"},
		{"unpack", zipNeutral, "--password", "x", "-d", filepath.Join(tmp, "x")},
	} {
		code, _, errOut := runCLI(t, args...)
		if code != 0 {
			t.Fatalf("zip password args %d (%v) code=%d stderr=%q", i, args, code, errOut)
		}
	}

	defaults := map[string]string{
		"foo.faw":         "foo",
		"dir/bar.zip":     "bar",
		"x.faw.001":       "x",
		"dir/name.FAW":    "name",
		"plain":           "plain",
		"dir/vol.faw.001": "vol",
	}
	for in, want := range defaults {
		if got := defaultDest(in); got != want {
			t.Fatalf("defaultDest(%q)=%q want %q", in, got, want)
		}
	}

	oldwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldwd)

	code, out, errOut := runCLI(t, "unpack", "a.faw")
	if code != 0 {
		t.Fatalf("unpack default dest code=%d stderr=%s", code, errOut)
	}
	if !strings.Contains(out, "Распаковано") {
		t.Fatalf("unpack stdout=%q", out)
	}
	if got, err := os.ReadFile(filepath.Join(tmp, "a", "src", "hello.txt")); err != nil || string(got) != "hello magic" {
		t.Fatalf("default dest content=%q err=%v", got, err)
	}
	if err := os.WriteFile("vol.faw.001", fawBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runCLI(t, "unpack", "vol.faw.001")
	if code != 0 {
		t.Fatalf("unpack .faw.001 default dest code=%d stderr=%s", code, errOut)
	}
	if got, err := os.ReadFile(filepath.Join(tmp, "vol", "src", "hello.txt")); err != nil || string(got) != "hello magic" {
		t.Fatalf("vol default dest content=%q err=%v", got, err)
	}
}

func TestVerifyZIPDetectsCRC(t *testing.T) {
	tmp := t.TempDir()
	zipPath := filepath.Join(tmp, "crc.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	hdr := &zip.FileHeader{Name: "a.txt", Method: zip.Store}
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	idx := bytes.Index(data, []byte("hello"))
	if idx < 0 {
		t.Fatal("payload not found in zip")
	}
	data[idx] = 'j'
	if err := os.WriteFile(zipPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runCLI(t, "verify", zipPath)
	if code != 1 || !strings.Contains(errOut, "проверка ZIP") {
		t.Fatalf("verify corrupted zip code=%d stderr=%q", code, errOut)
	}
}

func TestHelpVersionAndParseFlags(t *testing.T) {
	code, out, errOut := runCLI(t)
	if code != 2 || out != "" || !strings.Contains(errOut, "Использование") || !strings.Contains(errOut, "pack") || !strings.Contains(errOut, "unpack") {
		t.Fatalf("no args code=%d out=%q err=%q", code, out, errOut)
	}
	for _, arg := range []string{"help", "--help", "-h"} {
		code, out, errOut := runCLI(t, arg)
		if code != 0 || errOut != "" || !strings.Contains(out, "Использование") || !strings.Contains(out, "FAW 5") || !strings.Contains(out, "ZIP") {
			t.Fatalf("%s code=%d out=%q err=%q", arg, code, out, errOut)
		}
	}
	for _, arg := range []string{"version", "--version"} {
		code, out, errOut := runCLI(t, arg)
		if code != 0 || errOut != "" || out != versionText+"\n" {
			t.Fatalf("%s code=%d out=%q err=%q", arg, code, out, errOut)
		}
		if !strings.Contains(out, "Fawusk CLI 1.6 (Engine 4.5.0)") {
			t.Fatalf("version text=%q", out)
		}
	}
	code, _, errOut = runCLI(t, "bogus")
	if code != 2 || !strings.Contains(errOut, "неизвестная команда") {
		t.Fatalf("unknown cmd code=%d err=%q", code, errOut)
	}

	flags := map[string]string{"-o": "out", "--password": "password", "--format": "format"}
	vals, set, pos, err := parseFlags([]string{"a.txt", "--password=p w", "b.txt", "-o", "out.faw", "--format=zip"}, flags)
	if err != nil {
		t.Fatal(err)
	}
	if vals["out"] != "out.faw" || vals["password"] != "p w" || vals["format"] != "zip" {
		t.Fatalf("vals=%v", vals)
	}
	if !set["password"] || !set["out"] || !set["format"] {
		t.Fatalf("set=%v", set)
	}
	if len(pos) != 2 || pos[0] != "a.txt" || pos[1] != "b.txt" {
		t.Fatalf("pos=%v", pos)
	}
	vals, set, pos, err = parseFlags([]string{"--", "-o", "x", "--password"}, flags)
	if err != nil {
		t.Fatal(err)
	}
	if len(vals) != 0 || len(set) != 0 || len(pos) != 3 || pos[0] != "-o" || pos[1] != "x" || pos[2] != "--password" {
		t.Fatalf("after -- vals=%v set=%v pos=%v", vals, set, pos)
	}
	if _, _, _, err := parseFlags([]string{"--nope"}, flags); err == nil {
		t.Fatal("unknown flag accepted")
	}
	if _, _, _, err := parseFlags([]string{"-o"}, flags); err == nil {
		t.Fatal("missing flag value accepted")
	}
}

func TestCLISafetyRegressions(t *testing.T) {
	tmp := t.TempDir()
	srcDir := filepath.Join(tmp, "src")
	writeTestFile(t, filepath.Join(srcDir, "nested", "a.txt"), []byte("payload"))

	for _, out := range []string{
		filepath.Join(srcDir, "self.faw"),
		filepath.Join(srcDir, "nested", "self.zip"),
	} {
		code, _, errOut := runCLI(t, "pack", "-o", out, srcDir)
		if code != 1 || !strings.Contains(errOut, "внутри папки-источника") {
			t.Fatalf("pack inside input %s code=%d stderr=%q", out, code, errOut)
		}
		if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("pack inside input created %s", out)
		}
	}
	srcFile := filepath.Join(tmp, "source.faw")
	writeTestFile(t, srcFile, []byte("source"))
	code, _, errOut := runCLI(t, "pack", "-o", srcFile, srcFile)
	if code != 1 || !strings.Contains(errOut, "совпадает") {
		t.Fatalf("pack over source file code=%d stderr=%q", code, errOut)
	}
	if got, _ := os.ReadFile(srcFile); string(got) != "source" {
		t.Fatalf("source file changed: %q", got)
	}

	writeZipEntries := func(name string, entries []string) string {
		t.Helper()
		p := filepath.Join(tmp, name)
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		for _, entry := range entries {
			w, err := zw.Create(entry)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("data")); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		return p
	}

	dupCase := writeZipEntries("dup-case.zip", []string{"A.txt", "a.txt"})
	prefixCase := writeZipEntries("prefix-case.zip", []string{"Dir", "dir/x.txt"})
	unsafeZip := writeZipEntries("unsafe.zip", []string{"../evil.txt"})
	for i, zipPath := range []string{dupCase, prefixCase, unsafeZip} {
		dest := filepath.Join(tmp, fmt.Sprintf("safe-dest-%d", i))
		code, _, errOut := runCLI(t, "unpack", zipPath, "-d", dest)
		if code != 1 || !strings.Contains(errOut, "ZIP") {
			t.Fatalf("unsafe unpack %s code=%d stderr=%q", zipPath, code, errOut)
		}
		if _, err := os.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("unsafe unpack %s created dest", zipPath)
		}
		code, _, errOut = runCLI(t, "verify", zipPath)
		if code != 1 || !strings.Contains(errOut, "ZIP") {
			t.Fatalf("unsafe verify %s code=%d stderr=%q", zipPath, code, errOut)
		}
	}
	if _, err := os.Lstat(filepath.Join(tmp, "evil.txt")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("verify/unpack wrote outside")
	}
	code, _, errOut = runCLI(t, "verify", dupCase)
	if !strings.Contains(errOut, "повторяющаяся") {
		t.Fatalf("duplicate verify stderr=%q", errOut)
	}
	code, _, errOut = runCLI(t, "verify", prefixCase)
	if !strings.Contains(errOut, "конфликт") {
		t.Fatalf("prefix verify stderr=%q", errOut)
	}

	existingDest := filepath.Join(tmp, "existing-dest")
	writeTestFile(t, filepath.Join(existingDest, "keep.txt"), []byte("keep"))
	goodZip := writeZipEntries("good.zip", []string{"ok.txt"})
	if err := unpackZIP(goodZip, existingDest, ""); err == nil || !strings.Contains(err.Error(), "уже существует") {
		t.Fatalf("unpackZIP existing dest err=%v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(existingDest, "keep.txt")); string(got) != "keep" {
		t.Fatalf("unpackZIP changed existing dest: %q", got)
	}

	tmpFile := filepath.Join(tmp, "tmp-new")
	outFile := filepath.Join(tmp, "out-existing")
	writeTestFile(t, tmpFile, []byte("new"))
	writeTestFile(t, outFile, []byte("old"))
	if err := finishTempPath(tmpFile, outFile); err == nil || !strings.Contains(err.Error(), "уже существует") {
		t.Fatalf("finishTempPath existing err=%v", err)
	}
	if got, _ := os.ReadFile(outFile); string(got) != "old" {
		t.Fatalf("finishTempPath overwrote out: %q", got)
	}
	if got, _ := os.ReadFile(tmpFile); string(got) != "new" {
		t.Fatalf("finishTempPath removed tmp on failure: %q", got)
	}
}

func TestV15InteractiveAndCommandHelp(t *testing.T) {
	code, _, errOut := runCLI(t)
	if code != 2 || !strings.Contains(errOut, "fawusk-cli help") || !strings.Contains(errOut, "extract") {
		t.Fatalf("no args hint code=%d stderr=%q", code, errOut)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"pack", "--help"}, "pack -o"},
		{[]string{"unpack", "-h"}, "unpack <архив>"},
		{[]string{"extract", "--help"}, "алиас"},
		{[]string{"list", "--help"}, "list <архив>"},
		{[]string{"verify", "--help"}, "verify <архив>"},
		{[]string{"help", "pack"}, "FAW 5"},
		{[]string{"help", "verify"}, "test <архив>"},
	} {
		code, out, errOut := runCLI(t, tc.args...)
		if code != 0 || errOut != "" || !strings.Contains(out, tc.want) {
			t.Fatalf("args %v code=%d out=%q err=%q", tc.args, code, out, errOut)
		}
	}
	if code, _, errOut := runCLI(t, "help", "bogus"); code != 2 || !strings.Contains(errOut, "неизвестная команда") {
		t.Fatalf("help bogus code=%d err=%q", code, errOut)
	}

	got, err := splitCommandLine(`pack -o "C:\my dir\a b.faw" 'single q' --password "p w"`)
	want := []string{"pack", "-o", `C:\my dir\a b.faw`, "single q", "--password", "p w"}
	if err != nil || len(got) != len(want) {
		t.Fatalf("splitCommandLine=%v err=%v", got, err)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("splitCommandLine[%d]=%q want %q (all=%v)", i, got[i], want[i], got)
		}
	}
	if _, err := splitCommandLine(`pack "unterminated`); err == nil {
		t.Fatal("unterminated quote accepted")
	}

	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	writeTestFile(t, filepath.Join(src, "a.txt"), []byte("interactive payload\n"))
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(wd) }()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{
		"",
		"help",
		"version",
		"pack -o test.faw --format faw5 src",
		"list test.faw",
		"verify test.faw",
		"test test.faw",
		"unpack test.faw -d out",
		"extract test.faw -d out2",
		"pwd",
		"ls",
		"cd src",
		"pwd",
		"cd ..",
		"exit",
	}, "\n") + "\n"
	var outBuf, errBuf bytes.Buffer
	if rc := runInteractive(strings.NewReader(input), &outBuf, &errBuf); rc != 0 {
		t.Fatalf("runInteractive rc=%d err=%q", rc, errBuf.String())
	}
	out := outBuf.String()
	for _, wantSub := range []string{
		"Fawusk CLI", "интерактивный режим", "fawusk-cli> ", "Использование:",
		"Готово: test.faw", "OK FAW 5", "Распаковано: test.faw", "a.txt",
	} {
		if !strings.Contains(out, wantSub) {
			t.Fatalf("interactive output missing %q:\n%s", wantSub, out)
		}
	}
	if strings.Count(out, "OK FAW 5") != 2 {
		t.Fatalf("verify/test aliases not both ran:\n%s", out)
	}
	if !strings.Contains(out, filepath.Join(tmp, "src")) {
		t.Fatalf("cd/pwd did not reach src:\n%s", out)
	}
	for _, rel := range []string{filepath.Join("out", "src", "a.txt"), filepath.Join("out2", "src", "a.txt")} {
		data, err := os.ReadFile(filepath.Join(tmp, rel))
		if err != nil || string(data) != "interactive payload\n" {
			t.Fatalf("unpacked %s data=%q err=%v", rel, data, err)
		}
	}
	if errBuf.Len() != 0 {
		t.Fatalf("interactive stderr=%q", errBuf.String())
	}
	code, out, errOut = runCLI(t, "extract", filepath.Join(tmp, "test.faw"), "-d", filepath.Join(tmp, "out3"))
	if code != 0 || errOut != "" || !strings.Contains(out, "Распаковано") {
		t.Fatalf("one-shot extract code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runCLI(t, "test", filepath.Join(tmp, "test.faw"))
	if code != 0 || errOut != "" || !strings.Contains(out, "OK FAW 5") {
		t.Fatalf("one-shot test code=%d out=%q err=%q", code, out, errOut)
	}
}
