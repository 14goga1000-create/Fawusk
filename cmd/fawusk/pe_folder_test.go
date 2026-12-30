package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtractPEFolder(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	head, err := os.ReadFile(exe)
	if err != nil || len(head) < 2 || len(head) < 64 || head[0] != 'M' || head[1] != 'Z' {
		t.Skip("test binary is not a PE image")
	}
	dest := t.TempDir()
	if err := extractPEFolder(exe, dest); err != nil {
		t.Fatal(err)
	}
	summary, err := os.ReadFile(filepath.Join(dest, "Info", "Summary.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"File:", "Format:", "Machine:", "Sections:", "Import DLLs:"} {
		if !strings.Contains(string(summary), want) {
			t.Fatalf("summary missing %q:\n%s", want, summary)
		}
	}
	sections, err := os.ReadDir(filepath.Join(dest, "Sections"))
	if err != nil || len(sections) == 0 {
		t.Fatalf("sections folder empty or unreadable: %v", err)
	}
	imports, err := os.ReadDir(filepath.Join(dest, "Imports"))
	if err != nil || len(imports) == 0 {
		t.Fatalf("imports folder empty or unreadable: %v", err)
	}
	for _, name := range []string{"Exports/Exports.txt", "Metadata/DataDirectories.txt", "Metadata/VersionInfo.txt", "Strings/Strings.txt"} {
		if _, err := os.Stat(filepath.Join(dest, filepath.FromSlash(name))); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
}

func TestPESafeName(t *testing.T) {
	if got := peSafeName("a/b:c*?"); got != "a_b_c__" {
		t.Fatalf("unexpected safe name %q", got)
	}
	if got := peSafeName(".."); got != "item" {
		t.Fatalf("unexpected dot name %q", got)
	}
	used := map[string]bool{}
	if peUniqueName(used, "a") != "a" || peUniqueName(used, "a") != "a_2" || peUniqueName(used, "A") != "A_3" {
		t.Fatal("unique name failed")
	}
}
