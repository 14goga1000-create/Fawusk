package faw5

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

type fakeSizeInfo struct {
	fs.FileInfo
	size int64
}

func (f fakeSizeInfo) Size() int64 { return f.size }

func TestStatToRecDirForcesZeroSize(t *testing.T) {
	dir := t.TempDir()
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	rec := statToRec(dir, "empty", fakeSizeInfo{FileInfo: info, size: 4096}, true)
	if !rec.isDir || rec.size != 0 || rec.firstChunk != 0 || rec.chunkCount != 0 {
		t.Fatalf("dir record = %+v, want size/chunks zero", rec)
	}
	rec = statToRec(dir, "empty", info, true)
	if rec.size != 0 {
		t.Fatalf("real dir record size = %d, want 0", rec.size)
	}
}

func TestDirEntriesRoundTripVariants(t *testing.T) {
	root, want := makeTree(t)
	if len(want.dirs) == 0 {
		t.Fatal("test tree has no directories")
	}
	for _, secret := range [][]byte{nil, []byte("beta9-password")} {
		for _, recovery := range []int{0, 5} {
			opts := DefaultOptions()
			opts.ChunkMin = 128
			opts.ChunkAvg = 256
			opts.ChunkMax = 512
			opts.Password = secret
			opts.RecoveryPercent = recovery
			var buf bytes.Buffer
			st, err := Pack(&buf, []string{root}, opts)
			if err != nil {
				t.Fatalf("Pack(secret=%v, rec=%d): %v", secret != nil, recovery, err)
			}
			if st.Dirs == 0 {
				t.Fatalf("no directories in stats")
			}
			a, err := OpenReaderAt(bytes.NewReader(buf.Bytes()), int64(buf.Len()), OpenOptions{Password: secret})
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			for _, e := range a.Entries() {
				if e.IsDir && e.Size != 0 {
					t.Fatalf("dir entry %q has size %d", e.Name, e.Size)
				}
			}
			if err := a.Verify(); err != nil {
				t.Fatalf("Verify: %v", err)
			}
			a.Close()
		}
	}

	// Volume set with directories.
	opts := DefaultOptions()
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 128, 256, 512
	opts.VolumeSize = 512
	opts.RecoveryPercent = 5
	base := filepath.Join(t.TempDir(), "vol.faw5")
	if _, _, err := PackVolumes(base, []string{root}, opts); err != nil {
		t.Fatalf("PackVolumes: %v", err)
	}
	a, err := Open(base, OpenOptions{})
	if err != nil {
		t.Fatalf("Open volumes: %v", err)
	}
	for _, e := range a.Entries() {
		if e.IsDir && e.Size != 0 {
			t.Fatalf("volume dir entry %q has size %d", e.Name, e.Size)
		}
	}
	if err := a.Verify(); err != nil {
		t.Fatalf("Verify volumes: %v", err)
	}
	a.Close()

	// Update adding a nested directory tree keeps dir records zero-sized.
	addRoot, _ := makeTree(t)
	arch := filepath.Join(t.TempDir(), "upd.faw5")
	f, err := os.Create(arch)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Pack(f, []string{root}, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	f.Close()
	uopts := UpdateOptions{RecoveryPercent: 5}
	target := "nested"
	if _, err := UpdateFile(arch, []Change{{Kind: ChangeAdd, Source: addRoot, Path: target}}, OpenOptions{}, uopts); err != nil {
		t.Fatalf("UpdateFile: %v", err)
	}
	a, err = Open(arch, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range a.Entries() {
		if e.IsDir && e.Size != 0 {
			t.Fatalf("updated dir entry %q has size %d", e.Name, e.Size)
		}
	}
	if err := a.Verify(); err != nil {
		t.Fatalf("Verify update: %v", err)
	}
	a.Close()
}
