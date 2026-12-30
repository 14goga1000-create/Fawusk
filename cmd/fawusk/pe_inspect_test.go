package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInspectPEFile(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 2 || data[0] != 'M' || data[1] != 'Z' {
		if runtime.GOOS == "windows" {
			t.Fatalf("test executable is not a PE file")
		}
		t.Skip("test executable is not a PE file on this platform")
	}
	info, err := inspectPEFile(exe)
	if err != nil {
		t.Fatalf("inspectPEFile: %v", err)
	}
	if info.FileSize != int64(len(data)) {
		t.Fatalf("size = %d, want %d", info.FileSize, len(data))
	}
	if info.Is64 && runtime.GOOS == "windows" && runtime.GOARCH == "amd64" && !strings.Contains(info.Machine, "x64") {
		t.Fatalf("unexpected machine: %s", info.Machine)
	}
	if len(info.Sections) == 0 {
		t.Fatalf("no sections parsed")
	}
	if info.SizeOfImage == 0 || info.ImageBase == 0 {
		t.Fatalf("missing optional header fields: %+v", info)
	}
	text := formatPEInspectionText(info)
	for _, want := range []string{"Fawusk PE Inspector", "== SECTIONS ==", "Machine:", "Entry point:", "Subsystem:"} {
		if !strings.Contains(text, want) {
			t.Fatalf("report missing %q:\n%s", want, text[:min(len(text), 500)])
		}
	}
	if !peHeadMZ(exe) {
		t.Fatalf("peHeadMZ returned false for executable")
	}
}

func TestInspectPEFileRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	if _, err := inspectPEFile(filepath.Join(dir, "missing.exe")); err == nil {
		t.Fatal("expected error for missing file")
	}
	bad := filepath.Join(dir, "bad.exe")
	if err := os.WriteFile(bad, []byte("not a pe file at all, just plain text"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := inspectPEFile(bad); err == nil {
		t.Fatal("expected error for non-PE file")
	}
	short := filepath.Join(dir, "short.exe")
	if err := os.WriteFile(short, []byte("MZ"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := inspectPEFile(short); err == nil {
		t.Fatal("expected error for truncated file")
	}
	if isPEFileName("readme.txt") || !isPEFileName("setup.EXE") || !isPEFileName("dir/app.exe") {
		t.Fatal("isPEFileName mismatch")
	}
}

func TestPEHelpers(t *testing.T) {
	block := make([]byte, 0, 64)
	for _, r := range "FileDescription" {
		block = append(block, byte(r), 0)
	}
	block = append(block, 0, 0, 0, 0)
	for _, r := range "Fawusk test build" {
		block = append(block, byte(r), 0)
	}
	block = append(block, 0, 0)
	if got := peUTF16Value(block, "FileDescription"); got != "Fawusk test build" {
		t.Fatalf("peUTF16Value = %q", got)
	}
	ascii := []byte{0, 'H', 'e', 'l', 'l', 'o', ' ', 'W', 'o', 'r', 'l', 'd', 0, 'x'}
	utf16le := []byte{'T', 0, 'e', 0, 's', 0, 't', 0, 0, 0}
	data := append(append([]byte{}, ascii...), utf16le...)
	list, total := peExtractStrings(data)
	if total < 2 {
		t.Fatalf("strings total = %d (%v)", total, list)
	}
	joined := strings.Join(list, "\n")
	if !strings.Contains(joined, "Hello World") || !strings.Contains(joined, "Test") {
		t.Fatalf("strings = %v", list)
	}
	ent := peEntropy([]byte{0, 0, 1, 1})
	if ent < 0.99 || ent > 1.01 {
		t.Fatalf("entropy = %v", ent)
	}
}
