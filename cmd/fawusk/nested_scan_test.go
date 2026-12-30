package main

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"testing"
)

// zipStoredBytes builds a ZIP container with one stored (uncompressed) entry
// so tests can create nested containers whose raw bytes exceed the 16 MiB
// sample and exercise the bounded private-Temp spool path.
func zipStoredBytes(t *testing.T, name string, b []byte) []byte {
	t.Helper()
	var dst bytes.Buffer
	z := zip.NewWriter(&dst)
	w, e := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if e != nil {
		t.Fatal(e)
	}
	if _, e := w.Write(b); e != nil {
		t.Fatal(e)
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return dst.Bytes()
}

func nestedRowMap(r avResult) map[string]avFile {
	m := map[string]avFile{}
	for _, f := range r.Files {
		m[f.Path] = f
	}
	return m
}

func TestNestedScanExternalFormats(t *testing.T) {
	tarData := buildTarBytes(t, []tarTestEntry{
		{name: "eicar.txt", data: string(avEICAR(t))},
		{name: "notes.txt", data: "ordinary nested notes"},
	})
	isoData := buildTestISO(t, "rr", []isoTestFile{
		{"eicar.txt", string(avEICAR(t))},
		{"notes.txt", "ordinary nested notes"},
	})
	cases := []struct {
		name           string
		containerName  string
		data           []byte
		containerFmt   string // ContainerFormat assigned to decoded member rows
		expectedFormat string // Format (avMagic) of the container row when asserted
	}{
		{"tar", "inner.tar", tarData, "tar", ""},
		{"tar.gz", "inner.tar.gz", gzipBytes(t, tarData), "gzip", "gzip"},
		{"tar.xz", "inner.tar.xz", xzBytes(t, tarData), "xz", "xz"},
		{"tar.zst", "inner.tar.zst", zstdBytes(t, tarData), "zstd", "zstd"},
		{"iso", "disk.iso", isoData, "iso", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := avScanBytes(t, tc.containerName, tc.data, nil)
			if r.state() != "test" || r.TestSignal != 100 || r.MalwareSignal != 0 || !r.Complete || r.permitted() {
				t.Fatalf("state=%s test=%d mal=%d complete=%v findings=%+v", r.state(), r.TestSignal, r.MalwareSignal, r.Complete, r.Findings)
			}
			if len(r.Files) != 3 || r.Coverage.Status != "full" || r.Coverage.FilesFull != 3 || r.Coverage.FilesPartial != 0 || len(r.Coverage.SkippedTypes) != 0 {
				t.Fatalf("rows=%d coverage=%+v", len(r.Files), r.Coverage)
			}
			eicarPath := tc.containerName + "!/eicar.txt"
			notesPath := tc.containerName + "!/notes.txt"
			rows := nestedRowMap(r)
			er, ok := rows[eicarPath]
			if !ok || er.State != "test" || er.ContainerFormat != tc.containerFmt || er.Coverage.Status != "full" || er.Format != "text" {
				t.Fatalf("eicar row %s: ok=%v %+v", eicarPath, ok, er)
			}
			nr, ok := rows[notesPath]
			if !ok || nr.State != "clear" || nr.ContainerFormat != tc.containerFmt || nr.Coverage.Status != "full" || !nr.Complete {
				t.Fatalf("notes row %s: ok=%v %+v", notesPath, ok, nr)
			}
			if tc.expectedFormat != "" {
				pr := rows[tc.containerName]
				if pr.Format != tc.expectedFormat || pr.Coverage.Status != "full" || pr.State != "test" {
					t.Fatalf("container row: %+v", pr)
				}
			}
			if !hasFinding(r, "KNOWN_TEST_SIGNATURE", eicarPath, "EICAR") {
				t.Fatalf("EICAR finding in nested member missing: %+v", r.Findings)
			}
		})
	}
}

func TestNestedScanRAR7zZipAndBzip2(t *testing.T) {
	// RAR5 LZMA fixture inside a ZIP: decoded through walkNestedArchive with
	// ordinary member rows, formats and full coverage.
	rar := mustB64(t, rar5lzB64)
	r := avScanBytes(t, "bundle.zip", avZipBytes(t, "inner.rar", rar), nil)
	if r.state() != "clear" || !r.Complete || !r.ScanComplete || !r.permitted() || len(r.Findings) != 0 {
		t.Fatalf("ZIP/RAR not clear: state=%s complete=%v findings=%+v", r.state(), r.Complete, r.Findings)
	}
	if len(r.Files) != 5 || r.Coverage.Status != "full" || r.Coverage.FilesFull != 5 {
		t.Fatalf("ZIP/RAR rows=%d coverage=%+v", len(r.Files), r.Coverage)
	}
	rows := nestedRowMap(r)
	if f, ok := rows["bundle.zip!/inner.rar"]; !ok || f.Format != "rar" || f.ContainerFormat != "zip" || f.Coverage.Status != "full" || f.State != "clear" {
		t.Fatalf("nested RAR row: %+v ok=%v", f, ok)
	}
	for _, p := range []string{"notes.txt", "docs/Readme.txt", "data.bin"} {
		path := "bundle.zip!/inner.rar!/" + p
		if f, ok := rows[path]; !ok || f.ContainerFormat != "rar" || f.Coverage.Status != "full" || f.State != "clear" || !f.Complete {
			t.Fatalf("RAR member %s: ok=%v %+v", path, ok, f)
		}
	}

	// RAR5 solid direct nested file.
	r = avScanBytes(t, "solid.rar", mustB64(t, rar5SolidB64), nil)
	if r.state() != "clear" || !r.Complete || !r.permitted() || len(r.Files) != 4 || r.Coverage.Status != "full" {
		t.Fatalf("solid RAR: state=%s rows=%d coverage=%+v findings=%+v", r.state(), len(r.Files), r.Coverage, r.Findings)
	}

	// 7z fixture inside a ZIP.
	r = avScanBytes(t, "bundle.zip", avZipBytes(t, "inner.7z", mustB64(t, sevenCopyB64)), nil)
	if r.state() != "clear" || !r.Complete || !r.permitted() || len(r.Files) != 4 || r.Coverage.Status != "full" || r.Coverage.FilesFull != 4 {
		t.Fatalf("ZIP/7z: state=%s rows=%d coverage=%+v findings=%+v", r.state(), len(r.Files), r.Coverage, r.Findings)
	}
	rows = nestedRowMap(r)
	if f, ok := rows["bundle.zip!/inner.7z"]; !ok || f.Format != "7z" || f.ContainerFormat != "zip" || f.Coverage.Status != "full" || f.State != "clear" {
		t.Fatalf("nested 7z row: %+v ok=%v", f, ok)
	}
	for _, p := range []string{"large", "empty"} {
		path := "bundle.zip!/inner.7z!/" + p
		if f, ok := rows[path]; !ok || f.ContainerFormat != "7z" || f.Coverage.Status != "full" || f.State != "clear" {
			t.Fatalf("7z member %s: ok=%v %+v", path, ok, f)
		}
	}

	// bzip2 single-stream fixture: exposed entry strips the .bz2 suffix.
	r = avScanBytes(t, "notes.txt.bz2", mustB64(t, streamBZ2B64), nil)
	if r.state() != "clear" || !r.Complete || !r.permitted() || len(r.Files) != 2 || r.Coverage.Status != "full" {
		t.Fatalf("bzip2 stream: state=%s rows=%d coverage=%+v findings=%+v", r.state(), len(r.Files), r.Coverage, r.Findings)
	}
	rows = nestedRowMap(r)
	if f, ok := rows["notes.txt.bz2!/notes.txt"]; !ok || f.ContainerFormat != "bzip2" || f.Coverage.Status != "full" || f.State != "clear" {
		t.Fatalf("bzip2 member: %+v ok=%v", f, ok)
	}
}

func TestNestedScanMaliciousMembers(t *testing.T) {
	tarData := buildTarBytes(t, []tarTestEntry{
		{name: "run.ps1", data: "powershell -encodedcommand SQBFAFgA\n"},
		{name: "tool.exe", data: "\x01\x00\x02"},
		{name: "notes.txt", data: "ordinary"},
	})
	r := avScanBytes(t, "payload.tar", tarData, nil)
	if r.state() != "blocked" || !r.blocked() || r.MalwareSignal != 85 || !r.Complete || r.permitted() {
		t.Fatalf("malicious nested tar: state=%s mal=%d complete=%v findings=%+v", r.state(), r.MalwareSignal, r.Complete, r.Findings)
	}
	if len(r.Files) != 4 || r.Coverage.Status != "full" || r.Coverage.FilesFull != 4 {
		t.Fatalf("rows=%d coverage=%+v", len(r.Files), r.Coverage)
	}
	rows := nestedRowMap(r)
	if !hasFinding(r, "SCRIPT_CAPABILITY", "payload.tar!/run.ps1", "powershell") || rows["payload.tar!/run.ps1"].State != "blocked" {
		t.Fatalf("nested script capability missing: %+v", r.Findings)
	}
	if !hasFinding(r, "NESTED_EXECUTABLE", "payload.tar!/tool.exe", "") || rows["payload.tar!/tool.exe"].State != "blocked" {
		t.Fatalf("nested PE extension rule missing: %+v", r.Findings)
	}
	if rows["payload.tar!/notes.txt"].State != "clear" || rows["payload.tar!/notes.txt"].ContainerFormat != "tar" {
		t.Fatalf("benign member row: %+v", rows["payload.tar!/notes.txt"])
	}
	if rows["payload.tar"].State != "blocked" {
		t.Fatalf("container row should inherit blocked: %+v", rows["payload.tar"])
	}
}

func TestNestedScanErrorsAndUnsupported(t *testing.T) {
	// Encrypted RAR (encrypted headers) is a supported format but unsupported
	// content: partial/nested_container_unsupported, never clear.
	r := avScanBytes(t, "enc.rar", mustB64(t, rar5HEncB64), nil)
	f := r.Files[0]
	if f.Coverage.Status != "partial" || f.Coverage.SkippedType != "nested_container_unsupported" || f.State != "incomplete" {
		t.Fatalf("encrypted RAR row: %+v", f)
	}
	if r.Complete || r.permitted() || r.state() != "incomplete" || r.Coverage.SkippedTypes["nested_container_unsupported"] != 1 || len(r.Files) != 1 {
		t.Fatalf("encrypted RAR report: %+v", r.Coverage)
	}
	if len(r.Findings) == 0 || r.Findings[0].Rule != "NESTED_CONTAINER_NOT_SCANNED" {
		t.Fatalf("encrypted RAR finding: %+v", r.Findings)
	}

	// Corrupt/truncated containers of each external family: parse_error.
	badCases := []struct {
		name string
		b    []byte
	}{
		{"bad.rar", []byte("Rar!\x1a\x07\x00junk")},
		{"bad.7z", []byte("7z\xbc\xaf\x27\x1cjunk")},
		{"bad.gz", []byte("\x1f\x8b\x08\x00junk")},
		{"bad.xz", []byte("\xfd7zXZ\x00junk")},
		{"bad.zst", []byte("\x28\xb5\x2f\xfdjunk")},
		{"bad.tar", []byte("not a tar header at all")},
		{"bad.iso", []byte("tiny not iso")},
	}
	for _, tc := range badCases {
		r := avScanBytes(t, tc.name, tc.b, nil)
		if len(r.Files) < 1 {
			t.Fatalf("%s: no rows", tc.name)
		}
		for _, f := range r.Files {
			if f.Coverage.Status != "partial" || f.Coverage.SkippedType != "parse_error" || f.State == "clear" {
				t.Fatalf("%s row %s coverage/state: %+v state=%s", tc.name, f.Path, f.Coverage, f.State)
			}
		}
		if r.Complete || r.permitted() || r.state() != "incomplete" || r.Coverage.Status != "partial" || r.Coverage.SkippedTypes["parse_error"] != len(r.Files) {
			t.Fatalf("%s report: rows=%d coverage=%+v", tc.name, len(r.Files), r.Coverage)
		}
	}
}

func TestNestedScanLargeSpoolAndCap(t *testing.T) {
	big := bytes.Repeat([]byte("A"), (17<<20)+128)
	bigTar := buildTarBytes(t, []tarTestEntry{{name: "big.txt", data: string(big)}})

	// Valid external container >16 MiB is spooled and decoded natively.
	r := avScanBytes(t, "big.tar", bigTar, nil)
	if r.state() != "clear" || !r.Complete || !r.ScanComplete || !r.permitted() || len(r.Findings) != 0 {
		t.Fatalf("large spooled TAR not clear: state=%s complete=%v findings=%+v", r.state(), r.Complete, r.Findings)
	}
	if len(r.Files) != 2 || r.Coverage.Status != "full" || r.Coverage.FilesFull != 2 || r.Coverage.BytesAnalyzed != uint64(len(bigTar))+uint64(len(big)) {
		t.Fatalf("large spooled TAR rows=%d coverage=%+v", len(r.Files), r.Coverage)
	}
	rows := nestedRowMap(r)
	if f, ok := rows["big.tar!/big.txt"]; !ok || f.Size != uint64(len(big)) || f.Coverage.Status != "full" || f.ContainerFormat != "tar" || f.State != "clear" {
		t.Fatalf("spooled TAR member: ok=%v %+v", ok, f)
	}

	// The inert Temp spool exists while the writer is open and is removed by
	// Close (defer cleanup), even for a successful decode.
	a := newAVRun(context.Background(), avBuiltinDB, nil)
	w, e := a.file("big.tar", 0)
	if e != nil {
		t.Fatal(e)
	}
	aw := w.(*avWriter)
	if _, e := w.Write(bigTar); e != nil {
		t.Fatal(e)
	}
	if aw.spool == nil {
		t.Fatal("bounded Temp spool was not created for >16 MiB nested TAR")
	}
	spoolPath := aw.spool.path
	if st, e := os.Stat(spoolPath); e != nil || st.Size() != int64(len(bigTar)) {
		t.Fatalf("spool file before Close: %v size=%v want %d", e, st, len(bigTar))
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	if aw.spool != nil {
		t.Fatal("spool reference not released after Close")
	}
	if _, e := os.Stat(spoolPath); !os.IsNotExist(e) {
		t.Fatalf("private Temp spool not cleaned up: %v", e)
	}
	rr := a.finish()
	if rr.state() != "clear" || !rr.Complete || rr.Coverage.Status != "full" || len(rr.Files) != 2 {
		t.Fatalf("manual spooled scan: state=%s coverage=%+v rows=%d", rr.state(), rr.Coverage, len(rr.Files))
	}

	// Raw container over avNestedSpoolLimit: byte scanning/hash remain full,
	// but the nested container is not decoded and is reported over-limit.
	oldLimit := avNestedSpoolLimit
	avNestedSpoolLimit = 1024
	defer func() { avNestedSpoolLimit = oldLimit }()
	r = avScanBytes(t, "big.tar", bigTar, nil)
	f := r.Files[0]
	if len(r.Files) != 1 || f.Coverage.Status != "partial" || f.Coverage.SkippedType != "nested_archive_over_limit" || f.Coverage.BytesAnalyzed != uint64(len(bigTar)) || f.Coverage.BytesTotal != uint64(len(bigTar)) {
		t.Fatalf("over-cap TAR row: rows=%d coverage=%+v", len(r.Files), f.Coverage)
	}
	if r.Complete || r.permitted() || r.state() != "incomplete" || r.Coverage.Status != "partial" || r.Coverage.SkippedTypes["nested_archive_over_limit"] != 1 {
		t.Fatalf("over-cap TAR report: coverage=%+v complete=%v state=%s", r.Coverage, r.Complete, r.state())
	}
	if !hasFinding(r, "NESTED_ARCHIVE_LIMIT", "big.tar", "") {
		t.Fatalf("over-cap finding missing: %+v", r.Findings)
	}
}

func TestNestedScanDepthAndSizeLimits(t *testing.T) {
	// Four nested TAR levels: the fourth container is at depth 3 and must be
	// reported as depth_limit without decoding its child.
	l3 := buildTarBytes(t, []tarTestEntry{{name: "x.txt", data: "deep"}})
	l2 := buildTarBytes(t, []tarTestEntry{{name: "l3.tar", data: string(l3)}})
	l1 := buildTarBytes(t, []tarTestEntry{{name: "l2.tar", data: string(l2)}})
	l0 := buildTarBytes(t, []tarTestEntry{{name: "l1.tar", data: string(l1)}})
	r := avScanBytes(t, "outer.tar", l0, nil)
	if r.Complete || r.permitted() || r.state() != "incomplete" || len(r.Files) != 4 {
		t.Fatalf("nested depth limit: rows=%d state=%s complete=%v findings=%+v", len(r.Files), r.state(), r.Complete, r.Findings)
	}
	deepContainer := "outer.tar!/l1.tar!/l2.tar!/l3.tar"
	rows := nestedRowMap(r)
	for _, p := range []string{"outer.tar", "outer.tar!/l1.tar", "outer.tar!/l1.tar!/l2.tar", deepContainer} {
		f, ok := rows[p]
		if !ok || f.Coverage.Status != "partial" || f.Coverage.SkippedType != "depth_limit" || f.State != "incomplete" {
			t.Fatalf("depth row %s: ok=%v %+v", p, ok, f)
		}
	}
	if _, exists := rows[deepContainer+"/x.txt"]; exists {
		t.Fatalf("child beyond depth limit was decoded: %+v", rows)
	}

	// Declared nested member larger than the remaining 1 GiB nested budget:
	// rejected before opening with nested_limit, no child row.
	tarSmall := buildTarBytes(t, []tarTestEntry{{name: "x.txt", data: string(bytes.Repeat([]byte("x"), 64))}})
	a := newAVRun(context.Background(), avBuiltinDB, nil)
	w, e := a.file("small.tar", 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := w.Write(tarSmall); e != nil {
		t.Fatal(e)
	}
	a.nested = avNestedLimit - 10 // simulate an almost exhausted nested budget
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	r = a.finish()
	if len(r.Files) != 1 || r.Files[0].Coverage.SkippedType != "nested_limit" || r.Files[0].State != "incomplete" || r.Complete || r.permitted() {
		t.Fatalf("nested declared size limit: rows=%d row=%+v coverage=%+v", len(r.Files), r.Files[0], r.Coverage)
	}
	if r.Coverage.SkippedTypes["nested_limit"] != 1 {
		t.Fatalf("nested size skipped count: %+v", r.Coverage)
	}

	// Unknown-size single compressed stream exceeding remaining nested budget
	// is stopped while streaming (avWriter quota), both rows partial/nested_limit.
	gz := gzipBytes(t, bytes.Repeat([]byte("x"), 64))
	a = newAVRun(context.Background(), avBuiltinDB, nil)
	w, e = a.file("small.gz", 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := w.Write(gz); e != nil {
		t.Fatal(e)
	}
	a.nested = avNestedLimit - 10
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	r = a.finish()
	if r.Complete || r.permitted() || r.state() != "incomplete" || len(r.Files) != 2 {
		t.Fatalf("streamed nested limit: rows=%d state=%s complete=%v findings=%+v", len(r.Files), r.state(), r.Complete, r.Findings)
	}
	for _, f := range r.Files {
		if f.Coverage.Status != "partial" || f.Coverage.SkippedType != "nested_limit" || f.State != "incomplete" {
			t.Fatalf("streamed nested limit row %s: %+v", f.Path, f.Coverage)
		}
	}
	if r.Coverage.SkippedTypes["nested_limit"] != 2 {
		t.Fatalf("streamed nested limit skipped count: %+v", r.Coverage)
	}
}
