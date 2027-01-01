package faw5

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMemStressNoTempLeak(t *testing.T) {
	if os.Getenv("FAW_MEM_STRESS") != "1" {
		t.Skip("set FAW_MEM_STRESS=1")
	}
	tmp := t.TempDir()
	root := filepath.Join(tmp, "root")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "a.txt"), []byte("memory leak soak payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	arch := filepath.Join(tmp, "a.faw5")
	before := tempEntries("faw5-")
	for i := 0; i < 60; i++ {
		opts := DefaultOptions()
		opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 64, 128, 256
		opts.RecoveryPercent = 5
		opts.Password = []byte("pw")
		f, err := os.Create(arch)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Pack(f, []string{root}, opts); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		a, err := Open(arch, OpenOptions{Password: opts.Password})
		if err != nil {
			t.Fatal(err)
		}
		if err := a.Verify(); err != nil {
			t.Fatal(err)
		}
		rc, err := a.Open("root/sub/a.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(io.Discard, rc); err != nil {
			t.Fatal(err)
		}
		rc.Close()
		var rec bytes.Buffer
		if _, err := a.Recover(&rec); err != nil {
			t.Fatal(err)
		}
		a.Close()
		if _, err := RecoverFile(arch, OpenOptions{Password: opts.Password}); err != nil {
			t.Fatal(err)
		}
		if _, err := UpdateFile(arch, []Change{{Kind: ChangeAdd, Path: "new.txt", Source: filepath.Join(root, "sub", "a.txt")}}, OpenOptions{Password: opts.Password}, UpdateOptions{RecoveryPercent: 5}); err != nil {
			t.Fatal(err)
		}
	}
	after := tempEntries("faw5-")
	for name := range after {
		if !before[name] {
			t.Fatalf("leaked temp file: %s", name)
		}
	}
}

func tempEntries(prefix string) map[string]bool {
	out := make(map[string]bool)
	ents, _ := os.ReadDir(os.TempDir())
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), prefix) {
			out[e.Name()] = true
		}
	}
	return out
}
