package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestCoverageFullSmallFile(t *testing.T) {
	r := avScanBytes(t, "notes.txt", []byte("ordinary local document"), nil)
	if len(r.Files) != 1 {
		t.Fatal(r)
	}
	f := r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.Identity != "sha256_full" || f.Coverage.ContentRules != "all_bytes" {
		t.Fatal(f.Coverage)
	}
	if f.Coverage.BytesTotal != f.Size || f.Coverage.BytesAnalyzed != f.Size || f.Coverage.SkippedType != "" {
		t.Fatal(f.Coverage)
	}
	if r.Coverage.Status != "full" || r.Coverage.FilesTotal != 1 || r.Coverage.FilesFull != 1 || r.Coverage.FilesPartial != 0 || r.Coverage.FilesNone != 0 {
		t.Fatal(r.Coverage)
	}
	if !r.Complete || r.state() != "clear" || !r.permitted() {
		t.Fatal(r)
	}
}

func TestCoverageStreamedLargeData(t *testing.T) {
	a := newAVRun(context.Background(), avBuiltinDB, nil)
	w, e := a.file("big.bin", 0)
	if e != nil {
		t.Fatal(e)
	}
	chunk := make([]byte, 1<<20)
	for i := 0; i < 17; i++ {
		if _, e := w.Write(chunk); e != nil {
			t.Fatal(e)
		}
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	r := a.finish()
	f := r.Files[0]
	// Byte rules are streamed over every byte; a large data file is no longer
	// marked incomplete just because it exceeds the 16 MiB deep-analysis sample.
	if f.Coverage.Status != "full" || f.Coverage.Identity != "sha256_full" || f.Coverage.ContentRules != "all_bytes" {
		t.Fatal(f.Coverage)
	}
	if f.Coverage.BytesTotal != 17<<20 || f.Coverage.BytesAnalyzed != 17<<20 || f.Coverage.SkippedType != "" {
		t.Fatal(f.Coverage)
	}
	if r.Coverage.Status != "full" || r.Coverage.FilesPartial != 0 || len(r.Coverage.SkippedTypes) != 0 {
		t.Fatal(r.Coverage)
	}
	if !r.Complete || r.state() != "clear" || !r.permitted() || len(f.SHA256) != 64 {
		t.Fatal(r)
	}
}

func TestCoverageZeroByteFile(t *testing.T) {
	r := avScanBytes(t, "empty.txt", nil, nil)
	f := r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.Identity != "sha256_full" || f.Coverage.ContentRules != "not_applicable" {
		t.Fatal(f.Coverage)
	}
	if f.Coverage.BytesTotal != 0 || f.Coverage.BytesAnalyzed != 0 || f.Coverage.SkippedType != "" {
		t.Fatal(f.Coverage)
	}
	if !r.Complete || r.state() != "clear" || r.Coverage.Status != "full" || r.Coverage.FilesFull != 1 {
		t.Fatal(r)
	}
}

func TestCoverageNestedContainerUnsupported(t *testing.T) {
	// Encrypted nested RAR is recognised and decoded as far as possible, but
	// remains an unsupported nested container (no silent green).
	r := avScanBytes(t, "nested.rar", mustB64(t, rar5HEncB64), nil)
	f := r.Files[0]
	if f.Coverage.Status != "partial" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.SkippedType != "nested_container_unsupported" {
		t.Fatal(f.Coverage)
	}
	if f.Coverage.BytesAnalyzed != f.Coverage.BytesTotal || f.Coverage.BytesTotal != f.Size {
		t.Fatal(f.Coverage)
	}
	if r.Complete || r.Coverage.Status != "partial" || r.Coverage.SkippedTypes["nested_container_unsupported"] != 1 {
		t.Fatal(r)
	}
}

func TestCoverageLargeNestedZipReason(t *testing.T) {
	// A valid nested ZIP whose container bytes exceed the 16 MiB sample is
	// spooled to a bounded private Temp file and decoded natively: both the
	// container and its member are fully covered.
	big := zipStoredBytes(t, "big.txt", []byte(strings.Repeat("x", (17<<20)+10)))
	r := avScanBytes(t, "big.zip", big, nil)
	if len(r.Files) != 2 || r.Coverage.Status != "full" || r.Coverage.FilesFull != 2 || !r.Complete || r.state() != "clear" || !r.permitted() {
		t.Fatalf("large nested ZIP not decoded fully: files=%d coverage=%+v state=%s findings=%+v", len(r.Files), r.Coverage, r.state(), r.Findings)
	}
	for _, f := range r.Files {
		if f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.SkippedType != "" || f.Coverage.BytesAnalyzed != f.Coverage.BytesTotal || f.Coverage.BytesTotal != f.Size {
			t.Fatalf("%s coverage: %+v", f.Path, f.Coverage)
		}
	}

	// A corrupt ZIP over 16 MiB is spooled and fails decoding: the structural
	// reason is parse_error, never a silent full/clear row.
	a := newAVRun(context.Background(), avBuiltinDB, nil)
	w, _ := a.file("bad.zip", 0)
	if _, e := w.Write([]byte("PK\x03\x04")); e != nil {
		t.Fatal(e)
	}
	chunk := make([]byte, 1<<20)
	for i := 0; i < 17; i++ {
		if _, e := w.Write(chunk); e != nil {
			t.Fatal(e)
		}
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	br := a.finish()
	bf := br.Files[0]
	if bf.Coverage.Status != "partial" || bf.Coverage.ContentRules != "all_bytes" || bf.Coverage.SkippedType != "parse_error" {
		t.Fatal(bf.Coverage)
	}
	if bf.Coverage.BytesAnalyzed != bf.Size || bf.Coverage.BytesTotal != bf.Size {
		t.Fatal(bf.Coverage)
	}
	if br.Complete || br.permitted() || br.state() != "incomplete" || br.Coverage.SkippedTypes["parse_error"] != 1 {
		t.Fatal(br)
	}
}

func TestCoverageAncestorPropagation(t *testing.T) {
	// A small ZIP containing an unsupported nested container: the outer ZIP
	// must not stay "full" when its member was not decoded.
	r := avScanBytes(t, "outer.zip", avZipBytes(t, "inner.rar", mustB64(t, rar5HEncB64)), nil)
	byPath := map[string]avCoverage{}
	for _, f := range r.Files {
		byPath[f.Path] = f.Coverage
	}
	if byPath["outer.zip"].Status != "partial" {
		t.Fatalf("parent coverage: %+v", byPath)
	}
	nested := byPath["outer.zip!/inner.rar"]
	if nested.Status != "partial" || nested.SkippedType != "nested_container_unsupported" {
		t.Fatalf("nested coverage: %+v", byPath)
	}
	if r.Coverage.Status != "partial" || r.Complete || r.permitted() {
		t.Fatal(r)
	}
	if r.Coverage.SkippedTypes["nested_container_unsupported"] != 2 {
		t.Fatal(r.Coverage)
	}
}

func TestCoverageScriptAndTextStreamed(t *testing.T) {
	// Script and text heuristics no longer stop at 2 MB / 10 MB.
	script := append([]byte("echo hello\n"), bytes.Repeat([]byte(" "), 2_100_000)...)
	r := avScanBytes(t, "big.ps1", script, nil)
	f := r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.SkippedType != "" {
		t.Fatal(f.Coverage)
	}
	if f.Coverage.BytesAnalyzed != uint64(len(script)) || f.Coverage.BytesTotal != uint64(len(script)) {
		t.Fatal(f.Coverage)
	}
	// A harmless script is clear and permitted: SCRIPT_FILE no longer scores
	// by extension alone, while the streamed coverage stays full.
	if !r.Complete || r.state() != "clear" || !r.permitted() || len(r.Findings) != 0 {
		t.Fatal(r)
	}

	text := bytes.Repeat([]byte(" "), 10_100_000)
	r = avScanBytes(t, "big.txt", text, nil)
	f = r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.SkippedType != "" {
		t.Fatal(f.Coverage)
	}
	if f.Coverage.BytesAnalyzed != uint64(len(text)) || f.Coverage.BytesTotal != uint64(len(text)) {
		t.Fatal(f.Coverage)
	}
	if !r.Complete || r.state() != "clear" || !r.permitted() {
		t.Fatal(r)
	}
}

func TestCoverageInvariantAndJSON(t *testing.T) {
	cases := []struct {
		name string
		b    []byte
	}{
		{"ordinary.txt", []byte("ordinary")},
		{"empty.txt", nil},
		{"nested.rar", []byte("Rar!\x1a\x07")},
		{"big.dat", append([]byte{0}, bytes.Repeat([]byte("a"), 17<<20)...)},
	}
	for _, tc := range cases {
		r := avScanBytes(t, tc.name, tc.b, nil)
		if r.state() == "clear" && r.Coverage.Status != "full" {
			t.Fatalf("%s: clear with coverage %q", tc.name, r.Coverage.Status)
		}
		if r.Coverage.Status != "full" && r.permitted() {
			t.Fatalf("%s: permitted with coverage %q", tc.name, r.Coverage.Status)
		}
		if r.Coverage.Status == "full" && !r.Complete {
			t.Fatalf("%s: full coverage but incomplete", tc.name)
		}
		data, e := json.Marshal(r)
		if e != nil {
			t.Fatal(e)
		}
		var got avResult
		if e := json.Unmarshal(data, &got); e != nil {
			t.Fatal(e)
		}
		if got.Coverage.Status != r.Coverage.Status || len(got.Files) != len(r.Files) {
			t.Fatal(tc.name, got.Coverage, r.Coverage)
		}
		if len(got.Files) > 0 && got.Files[0].Coverage != r.Files[0].Coverage {
			t.Fatal(tc.name, got.Files[0].Coverage, r.Files[0].Coverage)
		}
	}
}

func TestCoverageLegacyReport(t *testing.T) {
	var r avResult
	old := `{"engine":"CustomAV","verdict":"NO POSITIVE MALWARE INDICATORS","complete":true,"scan_scope":"all_entries","files":[{"path":"a.txt","size":3,"state":"clear","scan_complete":true,"complete":true}]}`
	if e := json.Unmarshal([]byte(old), &r); e != nil {
		t.Fatal(e)
	}
	if r.Coverage.Status != "" || r.Files[0].Coverage.Status != "" {
		t.Fatal(r)
	}
	// Legacy reports without coverage metadata keep the old state logic.
	if r.state() != "clear" || !r.permitted() || !r.Complete {
		t.Fatal(r.state(), r.permitted(), r.Complete)
	}
	if r.summary() == "" || strings.Contains(r.summary(), "Покрытие") || strings.Contains(r.summary(), "Coverage") {
		t.Fatal(r.summary())
	}
}

func TestCoverageStateHardening(t *testing.T) {
	for _, status := range []string{"partial", "none"} {
		r := avResult{Complete: true, ScanComplete: true, ScanScope: "all_entries", Coverage: avResultCoverage{Status: status}}
		if r.permitted() {
			t.Fatalf("%s coverage permitted", status)
		}
		if r.state() != "incomplete" {
			t.Fatalf("%s coverage state=%s", status, r.state())
		}
		if r.Coverage.Status == status && (r.label() != tr("Проверка неполная · требуется решение пользователя")) {
			t.Fatalf("%s coverage label=%q", status, r.label())
		}
	}
}

func TestCoverageSignatureDBErrorIsNotGreen(t *testing.T) {
	a := newAVRun(context.Background(), []byte("{broken"), nil)
	w, e := a.file("notes.txt", 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := w.Write([]byte("ordinary text")); e != nil {
		t.Fatal(e)
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	r := a.finish()
	if r.Coverage.Status != "partial" || r.Coverage.SkippedTypes["parse_error"] != 1 {
		t.Fatal(r.Coverage)
	}
	if r.Coverage.FilesFull != 1 || r.Coverage.FilesPartial != 0 || r.Coverage.FilesTotal != 1 {
		t.Fatal(r.Coverage)
	}
	if r.Coverage.BytesAnalyzed != r.Coverage.BytesTotal || r.Coverage.BytesAnalyzed == 0 {
		t.Fatal(r.Coverage)
	}
	if r.Complete || r.ScanComplete || r.permitted() || r.state() != "incomplete" {
		t.Fatal(r.Complete, r.ScanComplete, r.permitted(), r.state())
	}
	if s := r.summary(); !strings.Contains(s, "Покрытие: частичное") || !strings.Contains(s, "ошибка разбора или чтения") {
		t.Fatal(s)
	}
}

func TestCoverageLocalized(t *testing.T) {
	old := currentSettings()
	defer settingsValue.Store(&old)
	s := defaultSettings()
	s.Language = "EN"
	settingsValue.Store(&s)
	c := avResultCoverage{Status: "partial", BytesTotal: 100, BytesAnalyzed: 50, SkippedTypes: map[string]int{"content_prefix_only": 1}}
	line := avCoverageLine(c)
	if !strings.Contains(line, "Coverage: partial") || strings.Contains(line, "Покрытие") {
		t.Fatal(line)
	}
	for _, skipped := range avSkippedOrder {
		if avSkippedText(skipped) == "" {
			t.Fatal(skipped)
		}
	}
	for skipped, want := range map[string]string{
		"pe_structure_prefix":          "PE structure parsed from the first 16 MiB only",
		"nested_archive_over_limit":    "nested archive exceeds the safe limit and was not unpacked",
		"nested_container_unsupported": "nested container was not unpacked",
	} {
		if got := avSkippedText(skipped); got != want {
			t.Fatalf("%s: %q", skipped, got)
		}
	}
	line = avCoverageLine(avResultCoverage{Status: "partial", BytesTotal: 200, BytesAnalyzed: 200, SkippedTypes: map[string]int{"pe_structure_prefix": 1}})
	if !strings.Contains(line, "Coverage: partial") || !strings.Contains(line, "PE structure parsed from the first 16 MiB only") {
		t.Fatal(line)
	}
	s.Language = "RU"
	settingsValue.Store(&s)
	if line := avCoverageLine(c); !strings.Contains(line, "Покрытие: частичное") || !strings.Contains(line, "первым 16 МиБ") {
		t.Fatal(line)
	}
	if got := avCoverageShort(avResultCoverage{Status: "full"}); got != "полное" {
		t.Fatal(got)
	}
	if got := avCoverageShort(avResultCoverage{Status: "none"}); got != "не установлено" {
		t.Fatal(got)
	}
}

func TestCoverageAggregateCounts(t *testing.T) {
	a := newAVRun(context.Background(), avBuiltinDB, nil)
	for _, row := range []struct {
		name string
		b    []byte
	}{{"a.txt", []byte("one")}, {"b.txt", []byte("two")}} {
		w, e := a.file(row.name, 0)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := w.Write(row.b); e != nil {
			t.Fatal(e)
		}
		if e := w.Close(); e != nil {
			t.Fatal(e)
		}
	}
	w, _ := a.file("big.zip", 0)
	if _, e := w.Write([]byte("PK\x03\x04")); e != nil {
		t.Fatal(e)
	}
	chunk := make([]byte, 1<<20)
	for i := 0; i < 17; i++ {
		if _, e := w.Write(chunk); e != nil {
			t.Fatal(e)
		}
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	r := a.finish()
	c := r.Coverage
	if c.Status != "partial" || c.FilesTotal != 3 || c.FilesFull != 2 || c.FilesPartial != 1 || c.FilesNone != 0 {
		t.Fatal(c)
	}
	if c.SkippedTypes["parse_error"] != 1 {
		t.Fatal(c)
	}
	if c.BytesTotal != 17<<20+4+6 || c.BytesAnalyzed != 17<<20+4+6 {
		t.Fatal(c)
	}
}

func TestCoverageCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := newAVRun(ctx, avBuiltinDB, nil)
	w, e := a.file("x.txt", 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := w.Write([]byte("x")); e == nil {
		t.Fatal("cancel ignored")
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	r := a.finish()
	if len(r.Files) != 1 || r.Files[0].Coverage.Status != "partial" || r.Files[0].Coverage.SkippedType != "scan_cancelled" {
		t.Fatal(r.Files)
	}
	if r.Coverage.Status == "full" || r.permitted() || r.Complete {
		t.Fatal(r)
	}
}

func TestCoverageReportTruncatedPartial(t *testing.T) {
	a := newAVRun(context.Background(), avBuiltinDB, nil)
	w, _ := a.file("a.txt", 0)
	if _, e := w.Write([]byte("x")); e != nil {
		t.Fatal(e)
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < avFindingLimit+1; i++ {
		a.add("medium", "R", string(rune(i+32)), "detail", "review", 0)
	}
	r := a.finish()
	if r.Coverage.Status != "partial" || r.Complete || !r.ReportTruncated {
		t.Fatal(r.Coverage, r.Complete, r.ReportTruncated)
	}
}
