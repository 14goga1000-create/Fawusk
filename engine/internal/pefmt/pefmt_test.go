package pefmt

import "testing"

func TestPEFileAndImports(t *testing.T) {
	data := testPE()
	f, err := NewFileBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.Machine != IMAGE_FILE_MACHINE_AMD64 || len(f.Sections) != 2 || f.Sections[0].Name != ".text" || f.Sections[1].VirtualAddress != 0x2000 {
		t.Fatalf("headers: %+v sections=%+v", f, f.Sections)
	}
	oh, ok := f.OptionalHeader.(*OptionalHeader64)
	if !ok || oh.AddressOfEntryPoint != 0x1000 {
		t.Fatalf("optional header: %#v", f.OptionalHeader)
	}
	libs, err := f.ImportedLibraries()
	if err != nil || len(libs) != 1 || libs[0] != "kernel32.dll" {
		t.Fatalf("libraries: %v %v", libs, err)
	}
	syms, err := f.ImportedSymbols()
	if err != nil || len(syms) != 2 || syms[0] != "CreateFileW" || syms[1] != "URLDownloadToFileW" {
		t.Fatalf("symbols: %v %v", syms, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileBytes([]byte("MZ")); err == nil {
		t.Fatalf("expected error on truncated PE")
	}
	if _, err := NewFileBytes(data[:0x60]); err == nil {
		t.Fatalf("expected error on truncated headers")
	}
}
