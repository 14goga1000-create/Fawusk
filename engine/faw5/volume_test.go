package faw5

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestPackVolumesRoundTrip(t *testing.T) {
	src, want := makeTree(t)
	dir := t.TempDir()
	base := filepath.Join(dir, "arc.faw")
	opts := DefaultOptions()
	opts.VolumeSize = 1024
	stats, paths, err := PackVolumes(base, []string{src}, opts)
	if err != nil {
		t.Fatalf("PackVolumes: %v", err)
	}
	if len(paths) < 2 {
		t.Fatalf("expected multiple volumes, got %d", len(paths))
	}
	if stats.Files != 6 || stats.Dirs != 4 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	for i, p := range paths {
		if p != volumePartName(base, i+1) {
			t.Fatalf("path %d = %q", i, p)
		}
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() > int64(opts.VolumeSize) {
			t.Fatalf("volume %d size %d > %d", i, info.Size(), opts.VolumeSize)
		}
		if i < len(paths)-1 && info.Size() != int64(opts.VolumeSize) {
			t.Fatalf("non-last volume %d size %d", i, info.Size())
		}
	}
	for _, openPath := range []string{paths[0], base} {
		a, err := Open(openPath, OpenOptions{})
		if err != nil {
			t.Fatalf("Open(%q): %v", openPath, err)
		}
		if err := a.Verify(); err != nil {
			t.Fatalf("Verify(%q): %v", openPath, err)
		}
		for name, data := range want.files {
			if got := readEntry(t, a, name); !bytes.Equal(got, data) {
				t.Fatalf("content mismatch for %s", name)
			}
		}
		out := filepath.Join(t.TempDir(), "out")
		if err := a.ExtractTo(out, ExtractOptions{Overwrite: true}); err != nil {
			t.Fatalf("ExtractTo: %v", err)
		}
		if err := a.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(out, "src", "a.bin"))
		if err != nil || !bytes.Equal(got, want.files["src/a.bin"]) {
			t.Fatalf("extracted file mismatch: %v", err)
		}
	}
	if VolumeCount(base) != len(paths) || !IsVolumePath(paths[0]) || IsVolumePath(base) {
		t.Fatalf("volume helpers mismatch")
	}
}

func TestPackVolumesErrors(t *testing.T) {
	src, _ := makeTree(t)
	dir := t.TempDir()
	base := filepath.Join(dir, "exists.faw")
	if err := os.WriteFile(volumePartName(base, 1), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	opts := DefaultOptions()
	opts.VolumeSize = 1024
	if _, _, err := PackVolumes(base, []string{src}, opts); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("existing volume err = %v", err)
	}
	opts.VolumeSize = 100
	if _, _, err := PackVolumes(filepath.Join(dir, "small.faw"), []string{src}, opts); err == nil {
		t.Fatal("expected invalid volume size error")
	}
	opts.VolumeSize = 1024
	opts.RecoveryPercent = 6
	if _, _, err := PackVolumes(filepath.Join(dir, "rec.faw"), []string{src}, opts); err == nil {
		t.Fatal("expected recovery percent error")
	}
	base2 := filepath.Join(dir, "trunc.faw")
	opts.RecoveryPercent = 0
	_, paths, err := PackVolumes(base2, []string{src}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 2 {
		t.Fatalf("need multiple volumes, got %d", len(paths))
	}
	if err := os.Remove(paths[len(paths)-1]); err != nil {
		t.Fatal(err)
	}
	if a, err := Open(base2, OpenOptions{}); err == nil {
		a.Close()
		t.Fatal("expected truncated volume set to fail")
	}
	if err := os.WriteFile(paths[0], []byte("bad"), 0644); err != nil {
		t.Fatal(err)
	}
	if a, err := Open(paths[0], OpenOptions{}); err == nil {
		a.Close()
		t.Fatal("expected corrupt first volume to fail")
	}
}
