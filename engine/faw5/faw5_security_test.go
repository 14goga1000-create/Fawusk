package faw5

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMalformedInputsNoPanic(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "data.bin", testData(9000), 0644, time.Unix(1700000000, 0))
	opts := DefaultOptions()
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 1024, 2048, 4096
	var buf bytes.Buffer
	if _, err := Pack(&buf, []string{root}, opts); err != nil {
		t.Fatal(err)
	}
	blob := buf.Bytes()
	check := func(b []byte) {
		a, err := OpenReaderAt(bytes.NewReader(b), int64(len(b)), OpenOptions{})
		if err != nil {
			return
		}
		_ = a.Verify()
		for _, e := range a.Entries() {
			if e.IsDir {
				continue
			}
			rc, err := a.Open(e.Name)
			if err != nil {
				continue
			}
			_, _ = io.Copy(io.Discard, rc)
			rc.Close()
		}
	}
	for n := 0; n < len(blob) && n < 160; n++ {
		check(blob[:n])
	}
	for n := len(blob) - 80; n <= len(blob); n++ {
		if n >= 0 {
			check(blob[:n])
		}
	}
	for i := 0; i < len(blob); i += 13 {
		for _, v := range []byte{0, 0xff, blob[i] ^ 0x5a} {
			mut := append([]byte(nil), blob...)
			mut[i] = v
			check(mut)
		}
	}
	// Deterministic pseudo-random byte streams.
	var state uint64 = 0x12345678
	next := func() byte {
		state = state*6364136223846793005 + 1442695040888963407
		return byte(state >> 33)
	}
	for k := 0; k < 120; k++ {
		n := 32 + int(next())*4
		b := make([]byte, n)
		for i := range b {
			b[i] = next()
		}
		if k%4 == 0 && len(blob) > 96 {
			copy(b, blob[:min(len(b), 96)])
		}
		check(b)
	}
}

func TestSafeTargetAndExtractSymlink(t *testing.T) {
	root := t.TempDir()
	if _, err := safeFaw5Target(root, "../evil"); err == nil {
		t.Fatal("traversal accepted")
	}
	if _, err := safeFaw5Target(root, "a/../../evil"); err == nil {
		t.Fatal("nested traversal accepted")
	}
	if _, err := safeFaw5Target(root, "C:/evil"); err == nil {
		t.Fatal("drive path accepted")
	}
	src := t.TempDir()
	writeTestFile(t, src, "secret.txt", []byte("payload"), 0644, time.Unix(1700000000, 0))
	var buf bytes.Buffer
	if _, err := Pack(&buf, []string{src}, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	a := openBytes(t, buf.Bytes(), OpenOptions{})
	dst := t.TempDir()
	outside := t.TempDir()
	linkPath := filepath.Join(dst, filepath.Base(src))
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	err := a.ExtractTo(dst, ExtractOptions{})
	if !errors.Is(err, errUnsafePath) {
		t.Fatalf("symlinked parent err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "secret.txt")); err == nil {
		t.Fatal("extracted through symlink outside root")
	}
	// Destination root itself a symlink.
	linkDst := filepath.Join(t.TempDir(), "linkdst")
	if err := os.Symlink(outside, linkDst); err == nil {
		if err := a.ExtractTo(linkDst, ExtractOptions{}); !errors.Is(err, errUnsafePath) {
			t.Fatalf("symlink destination err=%v", err)
		}
	}
	// Existing file symlink at target.
	dst2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dst2, filepath.Base(src)), 0755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(outside, "victim.txt")
	if err := os.WriteFile(victim, []byte("original"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(dst2, filepath.Base(src), "secret.txt")); err == nil {
		if err := a.ExtractTo(dst2, ExtractOptions{Overwrite: true}); !errors.Is(err, errUnsafePath) {
			t.Fatalf("symlink target err=%v", err)
		}
		got, _ := os.ReadFile(victim)
		if string(got) != "original" {
			t.Fatal("symlink target overwritten")
		}
	}
}

func TestExtractDirTimes(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "dir"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "dir", "f.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	mt := time.Unix(1600000000, 0).UTC()
	if err := os.Chtimes(filepath.Join(src, "dir", "f.txt"), mt, mt); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(src, "dir"), mt, mt); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(src, mt, mt); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := Pack(&buf, []string{src}, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	a := openBytes(t, buf.Bytes(), OpenOptions{})
	dst := t.TempDir()
	if err := a.ExtractTo(dst, ExtractOptions{}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dst, filepath.Base(src), "dir")
	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(mt) {
		t.Fatalf("dir mtime got %v want %v", info.ModTime(), mt)
	}
	fi, err := os.Stat(filepath.Join(p, "f.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(mt) {
		t.Fatalf("file mtime got %v want %v", fi.ModTime(), mt)
	}
}
