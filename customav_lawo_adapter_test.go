package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	lawoarch "engine/v2/archive"
)

func TestLawoAdapterPath(t *testing.T) {
	a := newAVRun(context.Background(), avBuiltinDB, nil)
	if a.result.LawoVersion != customAVLawoVersion() || a.result.LawoVersion == "" {
		t.Fatalf("lawo version not wired into CustomAV report: %q", a.result.LawoVersion)
	}
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	score, verdict, err := customAVLawoProbe(context.Background(), "e.txt", eicar)
	if err != nil || score != 100 || verdict != "TEST SIGNATURE DETECTED" {
		t.Fatalf("engine/av probe: score=%d verdict=%q err=%v", score, verdict, err)
	}
	if customAVLawoArchiveFormat() != "FAWARC01" {
		t.Fatalf("archive format = %q", customAVLawoArchiveFormat())
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "tree")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "e.txt"), eicar, 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := lawoarch.Pack(&buf, []string{root}, lawoarch.Options{}); err != nil {
		t.Fatal(err)
	}
	arc := filepath.Join(dir, "a.fawarc")
	if err := os.WriteFile(arc, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := customAVLawoScanFAWARC(context.Background(), arc)
	if err != nil || rep.Score != 100 || rep.ContainerFormat != "FAWARC01" {
		t.Fatalf("engine/av FAWARC scan: score=%d container=%q err=%v", rep.Score, rep.ContainerFormat, err)
	}
}
