package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type nestedTestResult struct {
	format  string
	visits  []archiveEntry
	data    map[string]string
	dirSeen bool
}

func runNestedCollect(t *testing.T, ctx context.Context, src nestedSource) (*nestedTestResult, error) {
	t.Helper()
	res := &nestedTestResult{data: map[string]string{}}
	format, e := walkNestedArchive(ctx, src, func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
		res.visits = append(res.visits, entry)
		if entry.Directory {
			res.dirSeen = true
			rc, oe := open(ctx)
			if oe != nil {
				return oe
			}
			b, re := io.ReadAll(rc)
			ce := rc.Close()
			if re == nil && ce == nil && len(b) != 0 {
				return errors.New("directory stream was not empty")
			}
			return nil
		}
		rc, oe := open(ctx)
		if oe != nil {
			return oe
		}
		b, re := io.ReadAll(rc)
		ce := rc.Close()
		if re != nil {
			return re
		}
		if ce != nil {
			return ce
		}
		res.data[entry.Name] = string(b)
		return nil
	})
	res.format = format
	return res, e
}

func TestNestedTARAndCompressedTARFromMemory(t *testing.T) {
	tarData := buildTarBytes(t, []tarTestEntry{
		{name: "dir/", dir: true},
		{name: "dir/a.txt", data: "alpha payload"},
		{name: "b.txt", data: "beta"},
	})
	cases := []struct {
		name   string
		data   []byte
		format string
	}{
		{"inner.tar", tarData, "tar"},
		{"inner.tar.gz", gzipBytes(t, tarData), "gzip"},
		{"inner.tar.xz", xzBytes(t, tarData), "xz"},
		{"inner.tar.zst", zstdBytes(t, tarData), "zstd"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, e := runNestedCollect(t, context.Background(), nestedSource{Name: tc.name, Data: tc.data})
			if e != nil {
				t.Fatal(e)
			}
			if res.format != tc.format {
				t.Fatalf("format=%q want %q", res.format, tc.format)
			}
			if len(res.visits) != 3 || !res.dirSeen {
				t.Fatalf("visits=%+v", res.visits)
			}
			if res.data["dir/a.txt"] != "alpha payload" || res.data["b.txt"] != "beta" {
				t.Fatalf("data=%+v", res.data)
			}
			var dir *archiveEntry
			for i := range res.visits {
				if res.visits[i].Name == "dir" && res.visits[i].Directory {
					dir = &res.visits[i]
				}
				if res.visits[i].Name == "b.txt" && (res.visits[i].Size != 4 || !res.visits[i].SizeKnown) {
					t.Fatalf("b.txt metadata=%+v", res.visits[i])
				}
			}
			if dir == nil {
				t.Fatalf("directory entry not visited: %+v", res.visits)
			}
		})
	}
}

func TestNestedSingleStreamsFromMemory(t *testing.T) {
	plain := []byte("Fawusk single stream payload\n")
	cases := []struct {
		name, fieldName, format string
		data                    []byte
		check                   func([]byte) bool
	}{
		{"sub/notes.txt.gz", "notes.txt", "gzip", gzipBytes(t, plain), func(b []byte) bool { return bytes.Equal(b, plain) }},
		{"sub/notes.txt.bz2", "notes.txt", "bzip2", mustB64(t, streamBZ2B64), func(b []byte) bool { return bytes.HasPrefix(b, []byte("Fawusk bzip2 stream test")) }},
		{"notes.txt.xz", "notes.txt", "xz", xzBytes(t, plain), func(b []byte) bool { return bytes.Equal(b, plain) }},
		{"notes.txt.zst", "notes.txt", "zstd", zstdBytes(t, plain), func(b []byte) bool { return bytes.Equal(b, plain) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, e := runNestedCollect(t, context.Background(), nestedSource{Name: tc.name, Data: tc.data})
			if e != nil {
				t.Fatal(e)
			}
			if res.format != tc.format || len(res.visits) != 1 || res.visits[0].Name != tc.fieldName || res.visits[0].SizeKnown {
				t.Fatalf("format=%q visits=%+v", res.format, res.visits)
			}
			if !tc.check([]byte(res.data[tc.fieldName])) {
				t.Fatalf("content=%q", res.data[tc.fieldName])
			}
		})
	}
}

func TestNestedRAR7zISOFromMemory(t *testing.T) {
	t.Run("rar5", func(t *testing.T) {
		res, e := runNestedCollect(t, context.Background(), nestedSource{Name: "dir/inner.rar", Data: mustB64(t, rar5lzB64)})
		if e != nil {
			t.Fatal(e)
		}
		if res.format != "rar" || !res.dirSeen {
			t.Fatalf("format=%q visits=%+v", res.format, res.visits)
		}
		if res.data["notes.txt"] != "Fawusk native RAR reader test.\nSecond line of plain text." ||
			res.data["docs/Readme.txt"] != "Subfolder entry: alpha 0.10 archive reader." || len(res.data["data.bin"]) != 256 {
			t.Fatalf("rar data lengths: notes=%q readme=%q data=%d", res.data["notes.txt"], res.data["docs/Readme.txt"], len(res.data["data.bin"]))
		}
	})
	t.Run("rar5-solid", func(t *testing.T) {
		res, e := runNestedCollect(t, context.Background(), nestedSource{Name: "solid.rar", Data: mustB64(t, rar5SolidB64)})
		if e != nil {
			t.Fatal(e)
		}
		if res.format != "rar" || len(res.data["notes.txt"]) != 57 || len(res.data["data.bin"]) != 256 {
			t.Fatalf("solid format=%q lengths notes=%d data=%d", res.format, len(res.data["notes.txt"]), len(res.data["data.bin"]))
		}
	})
	t.Run("rar3-unicode", func(t *testing.T) {
		res, e := runNestedCollect(t, context.Background(), nestedSource{Name: "r3.rar", Data: mustB64(t, rar3SubdirsB64)})
		if e != nil {
			t.Fatal(e)
		}
		for name, want := range map[string]string{
			"sub/dir1/file1.txt":         "file1\n",
			"sub/with space/long fn.txt": "long fn\n",
			"sub/üȵĩöḋè/file.txt":        "file\n",
		} {
			if res.data[name] != want {
				t.Fatalf("rar3 %s=%q want %q", name, res.data[name], want)
			}
		}
	})
	t.Run("7z", func(t *testing.T) {
		res, e := runNestedCollect(t, context.Background(), nestedSource{Name: "copy.7z", Data: mustB64(t, sevenCopyB64)})
		if e != nil {
			t.Fatal(e)
		}
		if res.format != "7z" || len(res.data) != 2 || len(res.data["large"]) != 21 || len(res.data["empty"]) != 0 {
			t.Fatalf("7z format=%q data=%+v", res.format, map[string]int{"large": len(res.data["large"]), "empty": len(res.data["empty"])})
		}
		res, e = runNestedCollect(t, context.Background(), nestedSource{Name: "lzma.7z", Data: mustB64(t, sevenLZMAB64)})
		if e != nil || res.format != "7z" || len(res.visits) != 10 {
			t.Fatalf("7z lzma: e=%v format=%q visits=%d", e, res.format, len(res.visits))
		}
	})
	t.Run("iso-rr", func(t *testing.T) {
		iso := buildTestISO(t, "rr", []isoTestFile{{"sub/inner.txt", "nested iso payload"}})
		res, e := runNestedCollect(t, context.Background(), nestedSource{Name: "disk.iso", Data: iso})
		if e != nil {
			t.Fatal(e)
		}
		if res.format != "iso" || res.data["sub/inner.txt"] != "nested iso payload" {
			t.Fatalf("iso format=%q data=%+v", res.format, res.data)
		}
		// ISO magic at offset 32769 is auto-detected from a non-.iso name.
		res, e = runNestedCollect(t, context.Background(), nestedSource{Name: "disk.bin", Data: iso})
		if e != nil || res.format != "iso" || res.data["sub/inner.txt"] != "nested iso payload" {
			t.Fatalf("iso autodetect: e=%v format=%q data=%+v", e, res.format, res.data)
		}
	})
	t.Run("iso-joliet", func(t *testing.T) {
		iso := buildTestISO(t, "joliet", []isoTestFile{{"Документы/Отчёт.txt", "joliet payload"}})
		res, e := runNestedCollect(t, context.Background(), nestedSource{Name: "joliet.iso", Data: iso})
		if e != nil {
			t.Fatal(e)
		}
		if res.format != "iso" || res.data["Документы/Отчёт.txt"] != "joliet payload" {
			t.Fatalf("joliet format=%q data=%+v", res.format, res.data)
		}
	})
}

func TestNestedFileAndReaderAtSources(t *testing.T) {
	dir := t.TempDir()
	tarData := buildTarBytes(t, []tarTestEntry{{name: "docs/inner.txt", data: "file source payload"}})
	gz := gzipBytes(t, tarData)
	p := filepath.Join(dir, "neutral.tmp")
	if e := os.WriteFile(p, gz, 0600); e != nil {
		t.Fatal(e)
	}
	f, e := os.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	// File source: Size 0 is resolved from Stat; Name supplies the original
	// nested entry name for detection and single-stream naming.
	res, e := runNestedCollect(t, context.Background(), nestedSource{Name: "dir/inner.tar.gz", File: f})
	if e != nil {
		t.Fatal(e)
	}
	if res.format != "gzip" || res.data["docs/inner.txt"] != "file source payload" {
		t.Fatalf("file source: format=%q data=%+v", res.format, res.data)
	}
	res, e = runNestedCollect(t, context.Background(), nestedSource{Name: "dir/inner.tar.gz", ReaderAt: f, Size: int64(len(gz))})
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	if res.format != "gzip" || res.data["docs/inner.txt"] != "file source payload" {
		t.Fatalf("readerAt source: format=%q data=%+v", res.format, res.data)
	}
	// Single compressed stream from a neutrally named file: entry name comes
	// from the original nested Name, not the temporary filename.
	streamP := filepath.Join(dir, "blob.bin")
	stream := gzipBytes(t, []byte("stream from temp"))
	os.WriteFile(streamP, stream, 0600)
	sf, e := os.Open(streamP)
	if e != nil {
		t.Fatal(e)
	}
	res, e = runNestedCollect(t, context.Background(), nestedSource{Name: "sub/notes.txt.gz", File: sf, Size: int64(len(stream))})
	sf.Close()
	if e != nil {
		t.Fatal(e)
	}
	if res.format != "gzip" || len(res.visits) != 1 || res.visits[0].Name != "notes.txt" || res.data["notes.txt"] != "stream from temp" {
		t.Fatalf("stream temp name: format=%q visits=%+v data=%+v", res.format, res.visits, res.data)
	}
}

func TestNestedVisitContract(t *testing.T) {
	tarData := buildTarBytes(t, []tarTestEntry{
		{name: "dir/", dir: true},
		{name: "a.txt", data: "alpha payload data"},
		{name: "b.txt", data: "beta"},
	})
	// Callback error identity: stop immediately, return the same error object.
	stopErr := errors.New("stop callback")
	seen := 0
	_, e := walkNestedArchive(context.Background(), nestedSource{Name: "x.tar", Data: tarData}, func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
		seen++
		if entry.Name == "a.txt" {
			return stopErr
		}
		return nil
	})
	if e != stopErr || !errors.Is(e, stopErr) {
		t.Fatalf("callback error identity lost: %v", e)
	}
	if seen != 2 { // dir, then a.txt; b.txt must not be visited
		t.Fatalf("visits after callback error: %d", seen)
	}
	// Early close + partial read: reader drains/validates and continues.
	var data = map[string]string{}
	_, e = walkNestedArchive(context.Background(), nestedSource{Name: "x.tar", Data: tarData}, func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
		if entry.Directory {
			return nil
		}
		rc, oe := open(ctx)
		if oe != nil {
			if _, e2 := open(ctx); e2 == nil {
				return errors.New("second open unexpectedly succeeded")
			}
			return oe
		}
		buf := make([]byte, 1)
		if _, re := rc.Read(buf); re != nil && re != io.EOF {
			return re
		}
		if ce := rc.Close(); ce != nil {
			return ce
		}
		data[entry.Name] = "closed-early"
		return nil
	})
	if e != nil || data["a.txt"] != "closed-early" || data["b.txt"] != "closed-early" {
		t.Fatalf("early close walk: e=%v data=%+v", e, data)
	}
	// Never calling open still validates/drains every entry.
	visits := 0
	if _, e = walkNestedArchive(context.Background(), nestedSource{Name: "x.tar", Data: tarData}, func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
		visits++
		return nil
	}); e != nil || visits != 3 {
		t.Fatalf("no-open walk: e=%v visits=%d", e, visits)
	}
	// Context cancellation during the walk stops promptly and maps to scan_cancelled.
	ctx, cancel := context.WithCancel(context.Background())
	_, e = walkNestedArchive(ctx, nestedSource{Name: "x.tar", Data: tarData}, func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
		if entry.Name == "dir" {
			cancel()
		}
		return nil
	})
	if e == nil || !errors.Is(e, context.Canceled) || nestedErrReason(e) != "scan_cancelled" {
		t.Fatalf("cancel walk: e=%v reason=%q", e, nestedErrReason(e))
	}
	canceled, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if _, e = walkNestedArchive(canceled, nestedSource{Name: "x.tar", Data: tarData}, func(context.Context, archiveEntry, func(context.Context) (io.ReadCloser, error)) error { return nil }); e == nil || nestedErrReason(e) != "scan_cancelled" {
		t.Fatalf("pre-canceled walk: e=%v", e)
	}
}

func TestNestedErrorsAndReasons(t *testing.T) {
	ctx := context.Background()
	// Not a supported external container with no identifier: explicit sentinel.
	_, e := walkNestedArchive(ctx, nestedSource{Name: "notes.txt", Data: []byte("ordinary text")}, func(context.Context, archiveEntry, func(context.Context) (io.ReadCloser, error)) error { return nil })
	if !errors.Is(e, errNestedNotAContainer) || nestedErrReason(e) != "" {
		t.Fatalf("not-a-container: e=%v reason=%q", e, nestedErrReason(e))
	}
	// A recognised magic/extension with broken content is parse_error, never notAContainer.
	corrupt := []struct {
		name string
		data []byte
	}{
		{"empty.rar", []byte{}},
		{"trunc.rar", mustB64(t, rar5lzB64)[:12]},
		{"trunc.7z", mustB64(t, sevenLZMAB64)[:len(mustB64(t, sevenLZMAB64))/2]},
		{"bad.iso", []byte("not an iso image")},
		{"bad.gz", []byte{0x1f, 0x8b, 0x08, 0x00, 0x01}},
		{"bad.tar", []byte("broken tar")},
	}
	for _, tc := range corrupt {
		_, e := walkNestedArchive(ctx, nestedSource{Name: tc.name, Data: tc.data}, func(context.Context, archiveEntry, func(context.Context) (io.ReadCloser, error)) error { return nil })
		if e == nil || errors.Is(e, errNestedNotAContainer) {
			t.Fatalf("%s: expected reader error, got %v", tc.name, e)
		}
		if r := nestedErrReason(e); r != "parse_error" {
			t.Fatalf("%s: reason=%q want parse_error, err=%v", tc.name, r, e)
		}
	}
	// Encrypted RAR containers are recognised as unsupported, not as corrupt.
	for _, tc := range []struct{ name, b64 string }{
		{"data-enc.rar", rar5EncB64},
		{"header-enc.rar", rar5HEncB64},
	} {
		_, e := walkNestedArchive(ctx, nestedSource{Name: tc.name, Data: mustB64(t, tc.b64)}, func(context.Context, archiveEntry, func(context.Context) (io.ReadCloser, error)) error { return nil })
		if e == nil || nestedErrReason(e) != "nested_container_unsupported" {
			t.Fatalf("%s: e=%v reason=%q", tc.name, e, nestedErrReason(e))
		}
	}
	// Explicit KindHint on broken content is parse_error, not "not a container".
	_, e = walkNestedArchive(ctx, nestedSource{Name: "empty-hint.rar", KindHint: archiveRAR}, func(context.Context, archiveEntry, func(context.Context) (io.ReadCloser, error)) error { return nil })
	if e == nil || nestedErrReason(e) != "parse_error" {
		t.Fatalf("hinted empty rar: e=%v reason=%q", e, nestedErrReason(e))
	}
	// Truncated compressed stream read during visitor copy: typed parse_error
	// survives being returned by the callback unchanged.
	tarData := buildTarBytes(t, []tarTestEntry{{name: "big.txt", data: strings.Repeat("compressible text line\n", 300)}})
	gz := gzipBytes(t, tarData)
	trunc := gz[:len(gz)/2]
	visitReadErr := error(nil)
	_, e = walkNestedArchive(ctx, nestedSource{Name: "trunc.tar.gz", Data: trunc}, func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
		rc, oe := open(ctx)
		if oe != nil {
			visitReadErr = oe
			return oe
		}
		_, re := io.Copy(io.Discard, rc)
		rc.Close()
		visitReadErr = re
		return re
	})
	if e == nil {
		t.Fatal("truncated tar.gz produced no error")
	}
	if visitReadErr != nil && !errors.Is(e, visitReadErr) && e != visitReadErr {
		// Wrapped/typed errors keep Unwrap identity; open-time errors are returned directly.
		t.Fatalf("callback error identity lost: e=%v read=%v", e, visitReadErr)
	}
	if nestedErrReason(e) != "parse_error" {
		t.Fatalf("truncated tar.gz reason=%q err=%v", nestedErrReason(e), e)
	}
	// Visitor returning nil after ignoring a truncated stream must still fail:
	// the reader drains/validates at finish.
	_, e = walkNestedArchive(ctx, nestedSource{Name: "trunc2.tar.gz", Data: trunc}, func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
		return nil
	})
	if e == nil || nestedErrReason(e) != "parse_error" {
		t.Fatalf("ignored truncated stream: e=%v reason=%q", e, nestedErrReason(e))
	}
	// Reason helper and typed classifiers.
	if nestedErrReason(nil) != "" || nestedErrReason(errors.New("plain")) != "parse_error" || nestedErrReason(context.Canceled) != "scan_cancelled" {
		t.Fatal("basic nestedErrReason mapping failed")
	}
	if r := nestedErrReason(encryptedArchiveError()); r != "nested_container_unsupported" {
		t.Fatalf("encrypted reason=%q", r)
	}
	if r := nestedErrReason(classifyNestedReaderError(errors.New("unsupported compression method"))); r != "nested_container_unsupported" {
		t.Fatalf("unsupported reason=%q", r)
	}
	if r := nestedErrReason(nestedLimitErr(errors.New("reader limit"))); r != "nested_limit" {
		t.Fatalf("limit reason=%q", r)
	}
	if r := nestedErrReason(classifyNestedReaderError(errors.New("too many ISO entries"))); r != "nested_limit" {
		t.Fatalf("library limit reason=%q", r)
	}
	// Source larger than the reader structural cap is nested_limit.
	bigSize := int64(maxTotal) + (1 << 30) + 1
	_, e = walkNestedArchive(ctx, nestedSource{Name: "x.tar", KindHint: archiveTAR, ReaderAt: bytes.NewReader([]byte("x")), Size: bigSize}, func(context.Context, archiveEntry, func(context.Context) (io.ReadCloser, error)) error { return nil })
	if e == nil || nestedErrReason(e) != "nested_limit" {
		t.Fatalf("oversized source: e=%v reason=%q", e, nestedErrReason(e))
	}
}

func TestNestedCorruptedInputsNoPanic(t *testing.T) {
	type sample struct {
		name string
		data []byte
	}
	tarData := buildTarBytes(t, []tarTestEntry{{name: "a.txt", data: "ordinary text file for nested corruption tests\n"}, {name: "b.bin", data: "\x00\x01\x02\x03"}})
	samples := []sample{
		{"x.rar", mustB64(t, rar5lzB64)},
		{"x3.rar", mustB64(t, rar3SubdirsB64)},
		{"x.7z", mustB64(t, sevenLZMAB64)},
		{"copy.7z", mustB64(t, sevenCopyB64)},
		{"x.iso", buildTestISO(t, "rr", []isoTestFile{{"sub/inner.txt", "nested"}})},
		{"joliet.iso", buildTestISO(t, "joliet", []isoTestFile{{"Документы/Отчёт.txt", "joliet"}})},
		{"x.tar", tarData},
		{"x.tar.gz", gzipBytes(t, tarData)},
		{"x.gz", gzipBytes(t, []byte("single compressed stream payload data"))},
		{"x.xz", xzBytes(t, []byte("single xz stream payload data"))},
		{"x.zst", zstdBytes(t, []byte("single zstd stream payload data"))},
		{"x.bz2", mustB64(t, streamBZ2B64)},
	}
	allowed := map[string]bool{"parse_error": true, "nested_container_unsupported": true, "nested_limit": true, "scan_cancelled": true}
	run := func(label string, data []byte, name string) {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("panic on corrupted nested %s: %v", label, r)
			}
		}()
		_, e := walkNestedArchive(context.Background(), nestedSource{Name: name, Data: data}, func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error {
			if entry.Directory {
				return nil
			}
			rc, oe := open(ctx)
			if oe != nil {
				return oe
			}
			_, re := io.Copy(io.Discard, rc)
			rc.Close()
			return re
		})
		if e != nil {
			if errors.Is(e, errNestedNotAContainer) {
				t.Fatalf("%s: corrupt container reported as non-container", label)
			}
			if reason := nestedErrReason(e); !allowed[reason] {
				t.Fatalf("%s: unexpected reason %q for %v", label, reason, e)
			}
		}
	}
	for _, s := range samples {
		for _, frac := range []float64{0.0, 0.25, 0.5, 0.9} {
			n := int(float64(len(s.data)) * frac)
			if n >= len(s.data) {
				n = len(s.data) - 1
			}
			if n < 0 {
				n = 0
			}
			run(s.name+"-trunc", append([]byte{}, s.data[:n]...), s.name)
		}
		for i := 0; i < 8; i++ {
			data := append([]byte{}, s.data...)
			if len(data) > 0 {
				data[(i*len(data))/8] ^= byte(0x5a + i)
			}
			run(s.name+"-flip", data, s.name)
		}
	}
}

func TestNestedKindAndFormatDetection(t *testing.T) {
	tarData := buildTarBytes(t, []tarTestEntry{{name: "a.txt", data: "hello"}})
	isoData := buildTestISO(t, "rr", []isoTestFile{{"a.txt", "hello"}})
	isoHead := isoData[:32774]
	if len(isoHead) != 32774 {
		t.Fatalf("iso fixture too short: %d", len(isoData))
	}
	magicCases := []struct {
		name string
		head []byte
		kind int
	}{
		{"x.rar", mustB64(t, rar5lzB64), archiveRAR},
		{"x.7z", mustB64(t, sevenCopyB64), archive7z},
		{"x.gz", gzipBytes(t, []byte("x")), archiveGZ},
		{"x.bz2", mustB64(t, streamBZ2B64), archiveBZ2},
		{"x.xz", xzBytes(t, []byte("x")), archiveXZ},
		{"x.zst", zstdBytes(t, []byte("x")), archiveZST},
		{"x.tar", tarData, archiveTAR},
		{"x.bin", tarData, archiveTAR},
		{"disk.bin", isoHead, archiveISO},
	}
	for _, tc := range magicCases {
		if k, ok := nestedKind(tc.name, tc.head[:min(32774, len(tc.head))]); !ok || k != tc.kind {
			t.Fatalf("nestedKind(%q) = %d,%v want %d", tc.name, k, ok, tc.kind)
		}
	}
	extCases := []struct {
		name string
		kind int
	}{
		{"a.rar", archiveRAR}, {"a.7z", archive7z}, {"a.iso", archiveISO}, {"a.tar", archiveTAR},
		{"a.gz", archiveGZ}, {"a.tgz", archiveGZ}, {"a.bz2", archiveBZ2}, {"a.tbz2", archiveBZ2}, {"a.tbz", archiveBZ2},
		{"a.xz", archiveXZ}, {"a.txz", archiveXZ}, {"a.zst", archiveZST}, {"a.tzst", archiveZST},
	}
	for _, tc := range extCases {
		if k, ok := nestedKind(tc.name, []byte("broken")); !ok || k != tc.kind {
			t.Fatalf("ext nestedKind(%q) = %d,%v want %d", tc.name, k, ok, tc.kind)
		}
	}
	// ZIP/FAW magic is never classified as an external container, regardless of extension.
	zipHead := append([]byte("PK\x03\x04"), []byte("payload")...)
	if _, ok := nestedKind("fake.rar", zipHead); ok {
		t.Fatal("ZIP magic classified as external container")
	}
	fawHead := append(append([]byte{}, fawMagic[:]...), 3, 0, 0, 0)
	if _, ok := nestedKind("fake.rar", fawHead); ok {
		t.Fatal("FAW magic classified as external container")
	}
	formats := map[int]string{archiveRAR: "rar", archive7z: "7z", archiveISO: "iso", archiveTAR: "tar", archiveGZ: "gzip", archiveBZ2: "bzip2", archiveXZ: "xz", archiveZST: "zstd"}
	for k, want := range formats {
		if got := nestedFormatName(k); got != want {
			t.Fatalf("nestedFormatName(%d)=%q want %q", k, got, want)
		}
	}
}
