package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

func TestStreamScanLargeDataBeyond16MiB(t *testing.T) {
	db := []byte(`{"version":1,"signatures":[{"id":"STREAM_LATE","type":"contains","pattern":"LATE-MARKER-2B","classification":"malware"}]}`)
	size := avSampleLimit + 4096
	data := make([]byte, size)
	data[0] = 0 // binary/data kind
	copy(data[size-14:], "LATE-MARKER-2B")
	r := avScanBytes(t, "large.bin", data, db)
	f := r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.Identity != "sha256_full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.SkippedType != "" {
		t.Fatal(f.Coverage)
	}
	if f.Coverage.BytesTotal != uint64(size) || f.Coverage.BytesAnalyzed != uint64(size) {
		t.Fatal(f.Coverage)
	}
	if r.Coverage.Status != "full" || r.Coverage.FilesFull != 1 || r.MalwareSignal != 100 || !r.blocked() || r.state() != "blocked" {
		t.Fatal(r)
	}
	if !r.Complete || r.permitted() {
		t.Fatal(r.Complete, r.permitted())
	}
	found := false
	for _, x := range r.Findings {
		found = found || (x.Rule == "KNOWN_SIGNATURE" && x.Path == "large.bin" && strings.Contains(x.Detail, "STREAM_LATE"))
	}
	if !found {
		t.Fatal(r.Findings)
	}

	// Large text beyond 16 MiB still gets text heuristics over all bytes.
	text := bytes.Repeat([]byte(" "), size)
	copy(text[size-32:], "powershell -encodedcommand")
	r = avScanBytes(t, "large.txt", text, nil)
	f = r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.BytesAnalyzed != uint64(size) || f.Coverage.SkippedType != "" {
		t.Fatal(f.Coverage)
	}
	if !r.Complete || r.state() != "blocked" || !r.blocked() {
		t.Fatal(r)
	}
	found = false
	for _, x := range r.Findings {
		found = found || (x.Rule == "HIGH_RISK_TEXT" && strings.Contains(x.Detail, "powershell") && strings.Contains(x.Detail, "encodedcommand"))
	}
	if !found {
		t.Fatal(r.Findings)
	}

	// Large scripts beyond 2 MiB and beyond 16 MiB keep streaming script rules.
	script := bytes.Repeat([]byte(" "), size)
	copy(script[size-32:], "powershell -encodedcommand")
	r = avScanBytes(t, "large.ps1", script, nil)
	f = r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.BytesAnalyzed != uint64(size) || f.Coverage.SkippedType != "" {
		t.Fatal(f.Coverage)
	}
	if !r.Complete || r.state() != "blocked" || !r.blocked() {
		t.Fatal(r)
	}
	found = false
	for _, x := range r.Findings {
		found = found || (x.Rule == "SCRIPT_CAPABILITY" && strings.Contains(x.Detail, "powershell"))
	}
	if !found {
		t.Fatal(r.Findings)
	}
}

func TestStreamPatternAcrossChunkBoundary(t *testing.T) {
	db := []byte(`{"version":1,"signatures":[{"id":"BOUND_CONTAINS","type":"contains","pattern":"AA-BOUNDARY-CONTAINS-BB","classification":"malware"},{"id":"BOUND_REGEX","type":"regex","pattern":"RX[0-9]{6}END","classification":"test"}]}`)
	data := make([]byte, 3*avChunkSize)
	data[0] = 0 // data kind
	copy(data[avChunkSize-7:], "AA-BOUNDARY-CONTAINS-BB")
	copy(data[2*avChunkSize-5:], "RX123456END")
	r := avScanBytes(t, "cross.bin", data, db)
	f := r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.BytesAnalyzed != uint64(len(data)) {
		t.Fatal(f.Coverage)
	}
	if r.MalwareSignal != 100 || r.TestSignal != 100 || !r.Complete {
		t.Fatal(r)
	}
	seen := map[string]bool{}
	for _, x := range r.Findings {
		if strings.HasPrefix(x.Rule, "KNOWN_") && strings.Contains(x.Rule, "SIGNATURE") {
			seen[strings.SplitN(x.Detail, ":", 2)[0]] = true
		}
	}
	if !seen["BOUND_CONTAINS"] || !seen["BOUND_REGEX"] {
		t.Fatal(r.Findings)
	}

	// Contextual text evidence and suspicious URLs must also survive chunk
	// boundaries: a strong command combination and a suspicious-host URL are
	// both split across the 1 MiB chunk boundary.
	text := bytes.Repeat([]byte(" "), 2*avChunkSize+1024)
	copy(text[avChunkSize-6:], "powershell -encodedcommand")
	copy(text[2*avChunkSize-8:], "http://203.0.113.9/x")
	r = avScanBytes(t, "cross.txt", text, nil)
	f = r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.BytesAnalyzed != uint64(len(text)) {
		t.Fatal(f.Coverage)
	}
	if !r.Complete || r.state() != "blocked" || !r.blocked() {
		t.Fatal(r)
	}
	gotText, gotURL := false, false
	for _, x := range r.Findings {
		gotText = gotText || (x.Rule == "HIGH_RISK_TEXT" && strings.Contains(x.Detail, "powershell") && strings.Contains(x.Detail, "encodedcommand"))
		gotURL = gotURL || (x.Rule == "UNEXPECTED_URL" && x.Detail == "203.0.113.9")
	}
	if !gotText || !gotURL {
		t.Fatal(r.Findings)
	}

	// A long base64 literal spanning the boundary is found by the script rule.
	script := bytes.Repeat([]byte(" "), avChunkSize+2048)
	copy(script[avChunkSize-100:], bytes.Repeat([]byte("A"), 200))
	r = avScanBytes(t, "cross.ps1", script, nil)
	f = r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.BytesAnalyzed != uint64(len(script)) {
		t.Fatal(f.Coverage)
	}
	found := false
	for _, x := range r.Findings {
		found = found || (x.Rule == "SCRIPT_CAPABILITY" && strings.Contains(x.Detail, "long_base64"))
	}
	if !found {
		t.Fatal(r.Findings)
	}
}

func TestLargeNestedZipAndFawSpooledCorrupt(t *testing.T) {
	size := avSampleLimit + 4096
	for _, tc := range []struct {
		name   string
		magic  []byte
		format string
	}{
		{"big.zip", []byte("PK\x03\x04"), "zip"},
		{"big.faw", fawMagic[:], "faw"},
	} {
		b := make([]byte, size)
		copy(b, tc.magic)
		r := avScanBytes(t, tc.name, b, nil)
		f := r.Files[0]
		// Containers over 16 MiB are now spooled to a bounded private Temp
		// file and decoded; corrupt bytes fail decoding with parse_error (not
		// a silent clear and no longer the old unconditional over-limit label).
		if f.Format != tc.format || f.Coverage.Status != "partial" || f.Coverage.ContentRules != "all_bytes" ||
			f.Coverage.SkippedType != "parse_error" {
			t.Fatal(tc.name, f.Coverage, f.Format)
		}
		if f.Coverage.BytesTotal != uint64(size) || f.Coverage.BytesAnalyzed != uint64(size) {
			t.Fatal(tc.name, f.Coverage)
		}
		if f.Complete || f.ScanComplete || f.State != "incomplete" || r.Complete || r.ScanComplete || r.permitted() || r.state() != "incomplete" {
			t.Fatal(tc.name, r)
		}
		if r.Coverage.Status != "partial" || r.Coverage.FilesPartial != 1 || r.Coverage.SkippedTypes["parse_error"] != 1 {
			t.Fatal(tc.name, r.Coverage)
		}
	}
}

func TestLargePEStillIncomplete(t *testing.T) {
	size := avSampleLimit + 4096
	pe := make([]byte, size)
	copy(pe, "MZ")
	r := avScanBytes(t, "big.exe", pe, nil)
	f := r.Files[0]
	if f.Format != "pe" || f.Coverage.Status != "partial" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.SkippedType != "pe_structure_prefix" {
		t.Fatal(f.Coverage, f.Format)
	}
	if f.Coverage.BytesTotal != uint64(size) || f.Coverage.BytesAnalyzed != uint64(size) {
		t.Fatal(f.Coverage)
	}
	if f.Complete || f.ScanComplete || f.State != "incomplete" || r.Complete || r.ScanComplete || r.permitted() || r.state() != "incomplete" {
		t.Fatal(r)
	}
	if r.Coverage.Status != "partial" || r.Coverage.FilesPartial != 1 || r.Coverage.SkippedTypes["pe_structure_prefix"] != 1 {
		t.Fatal(r.Coverage)
	}
	found := false
	for _, x := range r.Findings {
		found = found || (x.Rule == "PE_STRUCTURE_LIMIT" && x.Path == "big.exe")
	}
	if !found {
		t.Fatal(r.Findings)
	}

	// Streaming string rules still inspect bytes after the 16 MiB prefix.
	copy(pe[size-32:], "powershell -encodedcommand")
	r = avScanBytes(t, "big.exe", pe, nil)
	f = r.Files[0]
	if f.Coverage.Status != "partial" || f.Coverage.SkippedType != "pe_structure_prefix" || f.Coverage.BytesAnalyzed != uint64(size) {
		t.Fatal(f.Coverage)
	}
	if !r.blocked() || r.MalwareSignal < 40 || r.Complete || r.permitted() {
		t.Fatal(r)
	}
	found = false
	for _, x := range r.Findings {
		found = found || (x.Rule == "PE_HIGH_RISK_STRING" && strings.Contains(x.Detail, "powershell"))
	}
	if !found {
		t.Fatal(r.Findings)
	}
}

func TestNestedLargeDataStreamsFull(t *testing.T) {
	inner := make([]byte, avSampleLimit+4096)
	r := avScanBytes(t, "bundle.zip", avZipBytes(t, "big.bin", inner), nil)
	if !r.Complete || !r.ScanComplete || !r.permitted() || r.state() != "clear" || len(r.Files) != 2 {
		t.Fatal(r)
	}
	if r.Coverage.Status != "full" || r.Coverage.FilesFull != 2 || r.Coverage.FilesPartial != 0 {
		t.Fatal(r.Coverage)
	}
	byPath := map[string]avFile{}
	for _, f := range r.Files {
		byPath[f.Path] = f
	}
	for _, path := range []string{"bundle.zip", "bundle.zip!/big.bin"} {
		f := byPath[path]
		if f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.BytesAnalyzed != f.Coverage.BytesTotal {
			t.Fatal(path, f.Coverage)
		}
	}
	if got := byPath["bundle.zip!/big.bin"].Coverage.BytesAnalyzed; got != uint64(len(inner)) {
		t.Fatal(got)
	}
}

func TestCoverageInvariant(t *testing.T) {
	size := avSampleLimit + 4096
	largeData := make([]byte, size)
	largeData[0] = 0
	largePE := make([]byte, size)
	copy(largePE, "MZ")
	largeZip := make([]byte, size)
	copy(largeZip, "PK\x03\x04")
	largeText := bytes.Repeat([]byte(" "), size)
	cases := []struct {
		name string
		b    []byte
	}{
		{"ordinary.txt", []byte("ordinary")},
		{"empty.txt", nil},
		{"eicar.txt", avEICAR(t)},
		{"nested.rar", []byte("Rar!\x1a\x07")},
		{"large.bin", largeData},
		{"large.txt", largeText},
		{"large.exe", largePE},
		{"large.zip", largeZip},
		{"outer.zip", avZipBytes(t, "inner.rar", []byte("Rar!\x1a\x07"))},
	}
	for _, tc := range cases {
		r := avScanBytes(t, tc.name, tc.b, nil)
		if len(r.Files) == 0 {
			t.Fatal(tc.name, "no files")
		}
		for _, f := range r.Files {
			c := f.Coverage
			if c.Status != "full" && c.Status != "partial" && c.Status != "none" {
				t.Fatal(tc.name, f.Path, c)
			}
			if c.Identity != "sha256_full" || c.BytesTotal != f.Size {
				t.Fatal(tc.name, f.Path, c, f.Size)
			}
			if c.Status == "full" {
				if c.BytesAnalyzed != c.BytesTotal || c.SkippedType != "" || (c.ContentRules != "all_bytes" && c.ContentRules != "not_applicable") {
					t.Fatal(tc.name, f.Path, c)
				}
				if !f.Complete {
					t.Fatal(tc.name, f.Path, "full file marked incomplete")
				}
			} else {
				if f.Complete || f.ScanComplete {
					t.Fatal(tc.name, f.Path, "partial file marked complete")
				}
			}
			if f.State == "clear" && c.Status != "full" {
				t.Fatal(tc.name, f.Path, "clear with partial coverage")
			}
		}
		if r.Coverage.Status == "full" {
			if !r.Complete || r.Coverage.BytesAnalyzed != r.Coverage.BytesTotal || len(r.Coverage.SkippedTypes) != 0 {
				t.Fatal(tc.name, r.Coverage, r.Complete)
			}
		} else {
			if r.Complete || r.permitted() || r.state() == "clear" {
				t.Fatal(tc.name, r.Coverage, r.Complete, r.state())
			}
		}
		if r.state() == "clear" && (r.Coverage.Status != "full" || !r.Complete || !r.ScanComplete) {
			t.Fatal(tc.name, r.Coverage, r.Complete, r.ScanComplete, r.state())
		}
		if r.permitted() && (r.Coverage.Status != "full" || r.blocked() || !r.Complete) {
			t.Fatal(tc.name, r.Coverage, r.Complete, r.state())
		}
	}
}

func TestReportJSONCoverage(t *testing.T) {
	size := avSampleLimit + 4096
	data := make([]byte, size)
	pe := make([]byte, size)
	copy(pe, "MZ")
	zipData := make([]byte, size)
	copy(zipData, "PK\x03\x04")
	a := newAVRun(context.Background(), avBuiltinDB, nil)
	for _, row := range []struct {
		name string
		b    []byte
	}{{"data.bin", data}, {"pe.exe", pe}, {"zip.zip", zipData}} {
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
	r := a.finish()
	if r.Coverage.Status != "partial" || r.Coverage.FilesTotal != 3 || r.Coverage.FilesFull != 1 || r.Coverage.FilesPartial != 2 {
		t.Fatal(r.Coverage)
	}
	data, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	var raw map[string]any
	if e := json.Unmarshal(data, &raw); e != nil {
		t.Fatal(e)
	}
	for _, key := range []string{"complete", "scan_complete", "verdict", "limitations", "report_truncated", "coverage", "files"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("missing result field %q", key)
		}
	}
	cov, ok := raw["coverage"].(map[string]any)
	if !ok {
		t.Fatal("missing result coverage object")
	}
	for _, key := range []string{"status", "bytes_total", "bytes_analyzed", "files_total", "files_full", "files_partial", "files_none", "skipped_types"} {
		if _, ok := cov[key]; !ok {
			t.Fatalf("missing coverage field %q", key)
		}
	}
	skipped, ok := cov["skipped_types"].(map[string]any)
	if !ok || skipped["pe_structure_prefix"] != float64(1) || skipped["parse_error"] != float64(1) {
		t.Fatal(cov["skipped_types"])
	}
	files, ok := raw["files"].([]any)
	if !ok || len(files) != 3 {
		t.Fatal(raw["files"])
	}
	for i, item := range files {
		fm, ok := item.(map[string]any)
		if !ok {
			t.Fatal("file is not an object")
		}
		fc, ok := fm["coverage"].(map[string]any)
		if !ok {
			t.Fatalf("file %d missing coverage", i)
		}
		for _, key := range []string{"status", "identity", "content_rules", "bytes_total", "bytes_analyzed"} {
			if _, ok := fc[key]; !ok {
				t.Fatalf("file %d coverage missing %q", i, key)
			}
		}
		_, hasSkipped := fc["skipped_type"]
		if fc["status"] == "full" && hasSkipped {
			t.Fatalf("file %d full with skipped_type", i)
		}
		if fc["status"] == "partial" && !hasSkipped {
			t.Fatalf("file %d partial without skipped_type", i)
		}
	}
	var got avResult
	if e := json.Unmarshal(data, &got); e != nil {
		t.Fatal(e)
	}
	if got.Coverage.Status != r.Coverage.Status || got.Coverage.BytesTotal != r.Coverage.BytesTotal ||
		got.Coverage.BytesAnalyzed != r.Coverage.BytesAnalyzed || got.Coverage.FilesFull != r.Coverage.FilesFull ||
		got.Coverage.FilesPartial != r.Coverage.FilesPartial || len(got.Files) != len(r.Files) {
		t.Fatal(got.Coverage, r.Coverage)
	}
	for i := range r.Files {
		if got.Files[i].Coverage != r.Files[i].Coverage {
			t.Fatal(i, got.Files[i].Coverage, r.Files[i].Coverage)
		}
	}
	lims := strings.Join(r.Limitations, " ")
	if !strings.Contains(lims, "Byte rules stream over all bytes with bounded memory") ||
		!strings.Contains(lims, "PE structure is parsed from the first 16 MiB only") ||
		strings.Contains(lims, "16 MiB analysis sample per file; larger files are hashed fully but marked incomplete") {
		t.Fatal(r.Limitations)
	}

	// A full-coverage small report carries the same fields and stays green.
	small := avScanBytes(t, "notes.txt", []byte("ordinary"), nil)
	sdata, e := json.Marshal(small)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(sdata), `"coverage":{"status":"full"`) ||
		!strings.Contains(string(sdata), `"content_rules":"all_bytes"`) {
		t.Fatal(string(sdata))
	}
}

func TestStreamingMemoryBounded(t *testing.T) {
	a := newAVRun(context.Background(), avBuiltinDB, nil)
	w, e := a.file("huge.bin", 0)
	if e != nil {
		t.Fatal(e)
	}
	aw := w.(*avWriter)
	chunk := make([]byte, avChunkSize)
	writeChunks := func(n int) {
		for i := 0; i < n; i++ {
			if _, e := w.Write(chunk); e != nil {
				t.Fatal(e)
			}
		}
	}
	check := func(stage string) (winCap int) {
		if len(aw.pending) != 0 || aw.stream == nil {
			t.Fatalf("%s: stream not initialized or pending=%d", stage, len(aw.pending))
		}
		s := aw.stream
		if len(aw.sample) > avSampleLimit || len(aw.sample) != avSampleLimit {
			t.Fatalf("%s: sample length %d", stage, len(aw.sample))
		}
		maxBuf := s.overlap + avChunkSize
		if s.overlap != avStreamOverlap {
			t.Fatalf("%s: unexpected overlap %d", stage, s.overlap)
		}
		if len(s.buf) > maxBuf || cap(s.buf) > maxBuf {
			t.Fatalf("%s: stream buffer len=%d cap=%d > %d", stage, len(s.buf), cap(s.buf), maxBuf)
		}
		if len(s.low) > maxBuf || cap(s.low) > maxBuf {
			t.Fatalf("%s: lowercase buffer len=%d cap=%d > %d", stage, len(s.low), cap(s.low), maxBuf)
		}
		if len(s.mask) > maxBuf || cap(s.mask) > maxBuf {
			t.Fatalf("%s: mask buffer len=%d cap=%d > %d", stage, len(s.mask), cap(s.mask), maxBuf)
		}
		if len(s.buf) != s.tailLen || s.tailLen > s.overlap {
			t.Fatalf("%s: pending bytes=%d tail=%d", stage, len(s.buf)-s.tailLen, s.tailLen)
		}
		return cap(s.buf)
	}
	writeChunks(40) // 40 MiB > 16 MiB sample
	cap1 := check("40MiB")
	writeChunks(40) // 80 MiB total: bounds must not grow
	cap2 := check("80MiB")
	if cap1 != cap2 {
		t.Fatalf("stream buffer grew with file size: %d -> %d", cap1, cap2)
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	r := a.finish()
	f := r.Files[0]
	if f.Size != 80<<20 || f.Coverage.Status != "full" || f.Coverage.BytesTotal != 80<<20 || f.Coverage.BytesAnalyzed != 80<<20 {
		t.Fatal(f.Coverage, f.Size)
	}
	if !r.Complete || r.state() != "clear" || !r.permitted() || r.Coverage.BytesAnalyzed != 80<<20 {
		t.Fatal(r)
	}
}

func hasFinding(r avResult, rule, path, detailPart string) bool {
	for _, x := range r.Findings {
		if x.Rule == rule && x.Path == path && strings.Contains(x.Detail, detailPart) {
			return true
		}
	}
	return false
}

func TestStreamURLEdgeAndLargeTypes(t *testing.T) {
	// A URL ending exactly at EOF must not be dropped when the file length is
	// an exact multiple of the chunk size (the last chunk was scanned before
	// EOF was known and its tail is re-checked at Close).
	text := bytes.Repeat([]byte(" "), 3*avChunkSize)
	copy(text[len(text)-len("http://198.51.100.23/x"):], "http://198.51.100.23/x")
	r := avScanBytes(t, "eof.txt", text, nil)
	if f := r.Files[0]; f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.BytesAnalyzed != uint64(len(text)) {
		t.Fatal(f.Coverage)
	}
	if !r.Complete || r.state() != "review" || !hasFinding(r, "UNEXPECTED_URL", "eof.txt", "198.51.100.23") {
		t.Fatal(r.Findings)
	}

	// Same for a final partial chunk.
	text = bytes.Repeat([]byte(" "), 2*avChunkSize+100)
	copy(text[len(text)-len("http://198.51.100.24/y"):], "http://198.51.100.24/y")
	r = avScanBytes(t, "eof2.txt", text, nil)
	if f := r.Files[0]; f.Coverage.Status != "full" || f.Coverage.BytesAnalyzed != uint64(len(text)) {
		t.Fatal(f.Coverage)
	}
	if !r.Complete || r.state() != "review" || !hasFinding(r, "UNEXPECTED_URL", "eof2.txt", "198.51.100.24") {
		t.Fatal(r.Findings)
	}

	// An ordinary documentation URL ending at EOF is not a finding at all.
	text = bytes.Repeat([]byte(" "), 2*avChunkSize)
	copy(text[len(text)-len("https://tail-example.org/docs"):], "https://tail-example.org/docs")
	r = avScanBytes(t, "eof3.txt", text, nil)
	if f := r.Files[0]; f.Coverage.Status != "full" || f.Coverage.BytesAnalyzed != uint64(len(text)) {
		t.Fatal(f.Coverage)
	}
	if !r.Complete || r.state() != "clear" || !r.permitted() || len(r.Findings) != 0 {
		t.Fatal(r.Findings)
	}

	// Large PDF: active content and a suspicious URL beyond 16 MiB, coverage
	// stays full.
	pdf := make([]byte, avSampleLimit+8192)
	copy(pdf, "%PDF-1.7\n")
	copy(pdf[len(pdf)-4096:], "/JavaScript http://203.0.113.10/payload")
	r = avScanBytes(t, "large.pdf", pdf, nil)
	f := r.Files[0]
	if f.Format != "pdf" || f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.BytesAnalyzed != uint64(len(pdf)) {
		t.Fatal(f.Coverage, f.Format)
	}
	if !r.Complete || r.state() != "review" || !hasFinding(r, "PDF_ACTIVE_CONTENT", "large.pdf", "/javascript") || !hasFinding(r, "PDF_EXTERNAL_URL", "large.pdf", "203.0.113.10") {
		t.Fatal(r.Findings)
	}

	// Large ELF: shell/persistence hints after 16 MiB are still found.
	elf := make([]byte, avSampleLimit+8192)
	copy(elf, "\x7fELF")
	copy(elf[len(elf)-1024:], "ld_preload")
	r = avScanBytes(t, "large.elf", elf, nil)
	f = r.Files[0]
	if f.Format != "elf" || f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.BytesAnalyzed != uint64(len(elf)) {
		t.Fatal(f.Coverage, f.Format)
	}
	if !r.Complete || r.state() != "review" || !hasFinding(r, "ELF_SHELL_OR_PERSISTENCE", "large.elf", "ld_preload") {
		t.Fatal(r.Findings)
	}

	// Embedded PE beyond 16 MiB in a data file is reported with its absolute
	// offset and does not mark the data file partial.
	data := make([]byte, avSampleLimit+1<<20)
	data[0] = 0
	pos := len(data) - 4096
	copy(data[pos:], "MZ")
	binary.LittleEndian.PutUint32(data[pos+60:], 64)
	copy(data[pos+64:], "PE\x00\x00")
	r = avScanBytes(t, "carrier.dat", data, nil)
	f = r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.BytesAnalyzed != uint64(len(data)) {
		t.Fatal(f.Coverage)
	}
	if !r.Complete || r.state() != "review" || !hasFinding(r, "EMBEDDED_PE_SIGNATURE", "carrier.dat", strconv.Itoa(pos)) {
		t.Fatal(r.Findings)
	}
	found := false
	for _, x := range r.Findings {
		found = found || (x.Rule == "EMBEDDED_PE_SIGNATURE" && x.Path == "carrier.dat" && x.Detail == fmt.Sprintf(tr("Смещение %d"), pos))
	}
	if !found {
		t.Fatal(r.Findings)
	}
}

func TestStreamRegexAnchorFullFile(t *testing.T) {
	db := []byte(`{"version":1,"signatures":[{"id":"ANCHORED","type":"regex","pattern":"^START-ANCHOR","classification":"malware"}]}`)
	data := bytes.Repeat([]byte(" "), 2*avChunkSize)
	// The second stream window starts at chunk-overlap; a ^-anchored pattern
	// there must not count as a file-start match while the whole sample exists.
	copy(data[avChunkSize-avStreamOverlap:], "START-ANCHOR")
	r := avScanBytes(t, "full.txt", data, db)
	if r.blocked() || r.MalwareSignal != 0 || r.state() != "clear" || !r.Complete {
		t.Fatal(r.Findings, r.MalwareSignal, r.state())
	}
	// At the real file start it still matches.
	copy(data[:len("START-ANCHOR")], "START-ANCHOR")
	r = avScanBytes(t, "full.txt", data, db)
	if !r.blocked() || r.MalwareSignal != 100 {
		t.Fatal(r.Findings, r.MalwareSignal)
	}
}

func TestStreamURLCapNonBlocking(t *testing.T) {
	// 65 suspicious (IP-literal) URLs: the per-file collection cap keeps 64
	// findings, and it stays non-blocking (full coverage, no truncation).
	text := bytes.Repeat([]byte(" "), avSampleLimit+1<<20)
	for i := 0; i < 65; i++ {
		u := fmt.Sprintf("http://10.0.%d.%d/x", i/250, i%250+1)
		off := avSampleLimit + 1024 + i*15000
		copy(text[off:], u)
	}
	r := avScanBytes(t, "many.txt", text, nil)
	f := r.Files[0]
	if f.Coverage.Status != "full" || f.Coverage.ContentRules != "all_bytes" || f.Coverage.SkippedType != "" || f.Coverage.BytesAnalyzed != uint64(len(text)) {
		t.Fatal(f.Coverage)
	}
	n := 0
	for _, x := range r.Findings {
		if x.Rule == "UNEXPECTED_URL" && x.Path == "many.txt" {
			n++
		}
	}
	if n != avURLFindingLimit {
		t.Fatalf("URL findings=%d, want %d", n, avURLFindingLimit)
	}
	// The per-file URL finding cap limits report detail only; coverage stays
	// full and the report is not marked truncated.
	if !r.Complete || r.ReportTruncated || r.state() != "review" || r.Coverage.Status != "full" {
		t.Fatal(r.Complete, r.ReportTruncated, r.state(), r.Coverage)
	}
}
