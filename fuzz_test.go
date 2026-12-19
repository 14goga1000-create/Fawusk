package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf8"
)

var errFuzzReadCap = errors.New("fuzz read cap reached")

func assertSafeRelative(t *testing.T, out string) {
	t.Helper()
	if out == "" {
		t.Fatal("empty accepted name")
	}
	if !utf8.ValidString(out) {
		t.Fatalf("invalid UTF-8 accepted: %q", out)
	}
	if strings.ContainsAny(out, "\\:\x00") {
		t.Fatalf("unsafe character in %q", out)
	}
	if strings.HasPrefix(out, "/") || strings.HasSuffix(out, "/") {
		t.Fatalf("leading/trailing slash in %q", out)
	}
	for _, seg := range strings.Split(out, "/") {
		if seg == "" || seg == "." || seg == ".." {
			t.Fatalf("bad segment in %q", out)
		}
		if strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
			t.Fatalf("segment trailing dot/space in %q", out)
		}
		if strings.ContainsAny(seg, "<>\"|?*") {
			t.Fatalf("reserved character in %q", out)
		}
		base := strings.ToUpper(strings.TrimRight(strings.SplitN(seg, ".", 2)[0], " ."))
		switch base {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
			t.Fatalf("reserved device name accepted: %q", out)
		}
	}
	if again, err := safeName(out); err != nil || again != out {
		t.Fatalf("safeName not idempotent for %q: %q, %v", out, again, err)
	}
}

func FuzzSafeNameInvariants(f *testing.F) {
	for _, s := range []string{
		"docs/report.txt", "a/./b//c.txt", "dir/", "./x", "../x", "a/../../x",
		"/etc/passwd", "C:\\Windows\\win.ini", "CON", "nul.txt", "a/COM1 .log",
		"file.", "file ", "a/b\u0000c", "весна/отчёт.md", strings.Repeat("a/", 2000),
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		out, err := safeName(raw)
		if err != nil {
			return
		}
		assertSafeRelative(t, out)
	})
}

func FuzzExternalName(f *testing.F) {
	for _, s := range []string{"a/b.txt", "a\\b.txt", "./a//b/", "dir/", "/abs", "a/../b", "..", ".", "C:/x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		name, err := externalName(raw)
		if err != nil || name == "" {
			return
		}
		// Directory records end with "/" in externalName and are normalized by safeName.
		out, err := safeName(name)
		if err != nil {
			return
		}
		assertSafeRelative(t, out)
		if strings.HasSuffix(name, "/") && out+"/" != name {
			t.Fatalf("directory normalization mismatch: raw=%q name=%q out=%q", raw, name, out)
		}
	})
}

func FuzzISODirRecord(f *testing.F) {
	rec := make([]byte, 34)
	rec[0] = 34
	binary.LittleEndian.PutUint32(rec[2:6], 1)
	binary.LittleEndian.PutUint32(rec[10:14], 4)
	binary.LittleEndian.PutUint16(rec[28:30], 1)
	rec[32] = 1
	rec[33] = 'A'
	f.Add(rec)
	f.Add([]byte{34, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 'x'})
	f.Add([]byte{0, 1, 2, 3})
	f.Fuzz(func(t *testing.T, b []byte) {
		r, err := parseISODirRecord(b)
		if err != nil {
			return
		}
		_ = decodeISOIdent(r.ident, false)
		_ = decodeISOIdent(r.ident, true)
		_ = r.isDir()
	})
}

func buildFuzzTar(f *testing.F) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	_ = tw.WriteHeader(&tar.Header{Name: "dir/", Mode: 0o755, Typeflag: tar.TypeDir})
	_ = tw.WriteHeader(&tar.Header{Name: "dir/a.txt", Mode: 0o600, Size: 5, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("hello"))
	_ = tw.Close()
	return buf.Bytes()
}

func FuzzNestedStreamData(f *testing.F) {
	tarData := buildFuzzTar(f)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = zw.Write(tarData)
	_ = zw.Close()
	if bz, err := base64.StdEncoding.DecodeString(streamBZ2B64); err == nil {
		for _, pair := range []struct {
			kind int
			data []byte
		}{
			{archiveTAR, tarData},
			{archiveGZ, gz.Bytes()},
			{archiveBZ2, bz},
			{archiveXZ, []byte("\xfd7zXZ\x00\x00")},
			{archiveZST, []byte("\x28\xb5\x2f\xfd")},
		} {
			f.Add(uint8(pair.kind), pair.data)
		}
	}
	f.Fuzz(func(t *testing.T, k uint8, data []byte) {
		kinds := []int{archiveTAR, archiveGZ, archiveBZ2, archiveXZ, archiveZST}
		kind := kinds[int(k)%len(kinds)]
		if len(data) > 2<<20 {
			return
		}
		ctx := context.Background()
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		var total int64
		entries := 0
		_, err := walkNestedArchive(ctx, nestedSource{Name: "fuzz.bin", KindHint: kind, Data: data}, func(ctx context.Context, ent archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
			if ent.Directory {
				return nil
			}
			entries++
			if entries > 2000 {
				return errFuzzReadCap
			}
			rc, err := open(ctx)
			if err != nil {
				return err
			}
			n, err := io.Copy(io.Discard, io.LimitReader(rc, 1<<20))
			_ = rc.Close()
			if err != nil {
				return err
			}
			total += n
			if n >= 1<<20 || total >= 4<<20 {
				return errFuzzReadCap
			}
			return nil
		})
		if err != nil && err != errFuzzReadCap {
			var nre *nestedReasonError
			if errors.As(err, &nre) {
				switch nre.reason {
				case "parse_error", "nested_container_unsupported", "nested_limit", "scan_cancelled":
				default:
					t.Fatalf("unexpected nested reason %q: %v", nre.reason, err)
				}
			} else if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("unexpected untyped error: %v", err)
			}
		}
	})
}
