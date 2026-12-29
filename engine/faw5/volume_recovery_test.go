package faw5

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestVolumeUpdatePreservesRecovery(t *testing.T) {
	src, want := makeTree(t)
	dir := t.TempDir()
	base := filepath.Join(dir, "arc.faw")
	opts := DefaultOptions()
	opts.VolumeSize = 1024
	opts.RecoveryPercent = 5
	_, paths, err := PackVolumes(base, []string{src}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 2 {
		t.Fatalf("volumes=%d", len(paths))
	}
	extra := []byte("volume update payload\n")
	srcFile := uWrite(t, t.TempDir(), "added.txt", extra)
	if _, err := UpdateFile(base, []Change{{Kind: ChangeAdd, Path: "added.txt", Source: srcFile}}, OpenOptions{}, UpdateOptions{}); err != nil {
		t.Fatalf("UpdateFile: %v", err)
	}
	if n := VolumeCount(base); n < 2 {
		t.Fatalf("after update volumes=%d", n)
	}
	a, err := Open(base, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !a.HasRecovery() || a.RecoveryPercent() != 5 {
		t.Fatal("recovery lost after volume update")
	}
	if err := a.Verify(); err != nil {
		t.Fatalf("verify updated: %v", err)
	}
	if got := readEntry(t, a, "added.txt"); !bytes.Equal(got, extra) {
		t.Fatal("added content mismatch")
	}
	for name, data := range want.files {
		if got := readEntry(t, a, name); !bytes.Equal(got, data) {
			t.Fatalf("content mismatch %s", name)
		}
	}
	partSize := int64(opts.VolumeSize)
	off := a.payloadBase + int64(a.chunks[0].offset) + 1
	part := volumePartName(base, int(off/partSize)+1)
	local := off % partSize
	a.Close()
	f, err := os.OpenFile(part, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 1)
	if _, err := f.ReadAt(b, local); err != nil {
		t.Fatal(err)
	}
	b[0] ^= 0x5a
	if _, err := f.WriteAt(b, local); err != nil {
		t.Fatal(err)
	}
	f.Close()
	st, err := RecoverFile(base)
	if err != nil {
		t.Fatalf("RecoverFile: %v", err)
	}
	if st.RepairedChunks != 1 || st.MetadataRecovered {
		t.Fatalf("stats: %+v", st)
	}
	a, err = Open(base, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Verify(); err != nil {
		t.Fatalf("verify repaired: %v", err)
	}
	if got := readEntry(t, a, "added.txt"); !bytes.Equal(got, extra) {
		t.Fatal("added content mismatch after repair")
	}
}

func TestVolumeRecoverMetadataFallback(t *testing.T) {
	root, _ := recoveryTree(t)
	dir := t.TempDir()
	base := filepath.Join(dir, "meta.faw")
	opts := DefaultOptions()
	opts.VolumeSize = 1024
	opts.RecoveryPercent = 5
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 256, 512, 1024
	opts.Codec = CodecStore
	_, paths, err := PackVolumes(base, []string{root}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) < 2 {
		t.Fatalf("volumes=%d", len(paths))
	}
	raw, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	raw[0] ^= 0xff
	if err := os.WriteFile(paths[0], raw, 0644); err != nil {
		t.Fatal(err)
	}
	st, err := RecoverFile(base)
	if err != nil {
		t.Fatalf("RecoverFile: %v", err)
	}
	if !st.MetadataRecovered {
		t.Fatalf("stats: %+v", st)
	}
	a, err := Open(base, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateRecoveryPercentToggle(t *testing.T) {
	root, _ := recoveryTree(t)
	raw := packRecovery(t, root, 0, nil)
	p := filepath.Join(t.TempDir(), "toggle.faw5")
	if err := os.WriteFile(p, raw, 0644); err != nil {
		t.Fatal(err)
	}
	srcFile := uWrite(t, t.TempDir(), "add.txt", []byte("toggle"))
	if _, err := UpdateFile(p, []Change{{Kind: ChangeAdd, Path: "add.txt", Source: srcFile}}, OpenOptions{}, UpdateOptions{RecoveryPercent: 5}); err != nil {
		t.Fatal(err)
	}
	a, err := Open(p, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !a.HasRecovery() || a.RecoveryPercent() != 5 {
		t.Fatal("recovery not enabled by update")
	}
	a.Close()
	if _, err := UpdateFile(p, []Change{{Kind: ChangeDelete, Path: "add.txt"}}, OpenOptions{}, UpdateOptions{RecoveryPercent: -1}); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	a = openBytes(t, raw, OpenOptions{})
	if a.HasRecovery() || a.RecoveryPercent() != 0 {
		t.Fatal("recovery not disabled by update")
	}
	if err := a.Verify(); err != nil {
		t.Fatal(err)
	}
}
