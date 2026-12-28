package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFAW4CoreArchiveAPI(t *testing.T) {
	caps := FAW4Capabilities()
	if caps.Format != "FAW 4" || caps.Version != 4 || !caps.CanEncrypt || !caps.CanRecover || !caps.CanSplitVolumes {
		t.Fatalf("unexpected capabilities: %+v", caps)
	}
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(src, 0700); err != nil {
		t.Fatal(err)
	}
	payload := []byte(strings.Repeat("typed archive api\n", 4096))
	if err := os.WriteFile(filepath.Join(src, "file.txt"), payload, 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "api.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 2, NoSync: true})
	if err := packFAW4(ctx, []string{src}, out, 1, nil); err != nil {
		t.Fatal(err)
	}
	stats, err := InspectFAW4(context.Background(), out, "")
	if err != nil || stats.Files != 1 || stats.UncompressedSize != uint64(len(payload)) {
		t.Fatalf("InspectFAW4: stats=%+v err=%v", stats, err)
	}
	report, err := VerifyFAW4(context.Background(), out, "", nil)
	if err != nil || report.FilesChecked != 1 || report.BytesChecked != uint64(len(payload)) {
		t.Fatalf("VerifyFAW4: report=%+v err=%v", report, err)
	}
	plan, err := PreviewFAW4Repair(context.Background(), out)
	if err != nil || !plan.HasRecovery || plan.RepairableSlices != 0 {
		t.Fatalf("PreviewFAW4Repair: plan=%+v err=%v", plan, err)
	}
	_ = runtime.GOOS
}

func TestHashArchiveRejectsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires privileges on many Windows systems")
	}
	root := t.TempDir()
	target := filepath.Join(root, "target.faw")
	if err := os.WriteFile(target, []byte("archive"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.faw")
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if _, _, err := hashArchive(context.Background(), link); err == nil {
		t.Fatal("hashArchive followed symbolic link")
	}
}
