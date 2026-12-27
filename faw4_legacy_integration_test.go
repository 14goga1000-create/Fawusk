package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func legacyFaw4PseudoRandom(seed uint64, n int) []byte {
	b := make([]byte, n)
	x := seed | 1
	for i := range b {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		b[i] = byte(x >> 32)
	}
	return b
}

func legacyFaw4Fixture(t *testing.T, compSize, randSize int) (root, src string, want map[string][]byte) {
	t.Helper()
	root = t.TempDir()
	src = filepath.Join(root, "src")
	if e := os.MkdirAll(filepath.Join(src, "dir", "sub"), 0700); e != nil {
		t.Fatal(e)
	}
	want = map[string][]byte{
		"a.txt":             []byte(strings.Repeat("alpha beta gamma delta\n", compSize/22+1)),
		"dir/b.bin":         legacyFaw4PseudoRandom(0x1234567, randSize),
		"dir/sub/empty.txt": {},
		"dir/повтор.txt":    []byte(strings.Repeat("Ж", compSize/2+1)),
	}
	for rel, data := range want {
		if e := os.WriteFile(filepath.Join(src, filepath.FromSlash(rel)), data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	return root, src, want
}

func legacyFaw4CheckExtracted(t *testing.T, dest string, want map[string][]byte) {
	t.Helper()
	for rel, data := range want {
		got, e := os.ReadFile(filepath.Join(dest, "src", filepath.FromSlash(rel)))
		if e != nil {
			t.Fatalf("read extracted %s: %v", rel, e)
		}
		if !bytes.Equal(got, data) {
			t.Fatalf("extracted %s differs (%d vs %d bytes)", rel, len(got), len(data))
		}
	}
}

// TestFAW4LegacyFAW3StillWorks checks root format dispatch: explicit faw3
// still writes/reads FAW 3 while the default "faw" now selects FAW 4.
func TestFAW4LegacyFAW3StillWorks(t *testing.T) {
	root, src, want := legacyFaw4Fixture(t, 16<<10, 40<<10)
	out3 := filepath.Join(root, "legacy.faw")
	if e := pack(context.Background(), []string{src}, out3, "faw3", 3, nil); e != nil {
		t.Fatal(e)
	}
	raw, _ := os.ReadFile(out3)
	if binary.LittleEndian.Uint16(raw[8:10]) != 3 {
		t.Fatalf("format faw3 wrote version %d", binary.LittleEndian.Uint16(raw[8:10]))
	}
	if _, e := readCatalogue(context.Background(), out3); e != nil {
		t.Fatalf("FAW3 catalogue: %v", e)
	}
	dest3 := filepath.Join(root, "out3")
	if e := unpack(context.Background(), out3, dest3, nil); e != nil {
		t.Fatalf("FAW3 unpack: %v", e)
	}
	legacyFaw4CheckExtracted(t, dest3, want)

	outDefault := filepath.Join(root, "default.faw")
	if e := pack(context.Background(), []string{src}, outDefault, "faw", 3, nil); e != nil {
		t.Fatal(e)
	}
	rawDefault, _ := os.ReadFile(outDefault)
	if binary.LittleEndian.Uint16(rawDefault[8:10]) != 4 {
		t.Fatalf("format faw wrote version %d, want 4", binary.LittleEndian.Uint16(rawDefault[8:10]))
	}
	dest4 := filepath.Join(root, "out4")
	if e := unpack(context.Background(), outDefault, dest4, nil); e != nil {
		t.Fatalf("FAW4 default unpack: %v", e)
	}
	legacyFaw4CheckExtracted(t, dest4, want)
}
