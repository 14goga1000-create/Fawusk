package faw4

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestInspectVerifyAndRepairPreview(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"00-empty":     nil,
		"a.txt":        []byte(strings.Repeat("faw4 beta2 ", 9000)),
		"m-empty":      nil,
		"sub/data.bin": faw4PseudoRandom(19, 300<<10),
		"zz-empty":     nil,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(src, filepath.FromSlash(name)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(root, "archive.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 5, NoSync: true})
	if err := packFAW4(ctx, []string{src}, out, 1, nil); err != nil {
		t.Fatal(err)
	}
	stats, err := Inspect(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Files != len(files) || stats.Directories != 2 || stats.Entries != len(files)+2 || stats.Blocks == 0 || !stats.HasRecovery || stats.Volumes != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	report, err := Verify(context.Background(), out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.FilesChecked != len(files) || report.BlocksChecked != stats.Blocks || report.BytesChecked != stats.UncompressedSize {
		t.Fatalf("unexpected verify report: %+v", report)
	}
	panicReport, err := Verify(context.Background(), out, func(int, string) { panic("observer panic") })
	if err != nil {
		t.Fatalf("Verify failed after progress panic: %v", err)
	}
	if panicReport != report {
		t.Fatalf("progress panic changed report: got %+v, want %+v", panicReport, report)
	}
	plan, err := PreviewRepair(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.HasRecovery || plan.RecoveryPercent != 5 || plan.RepairableSlices != 0 || plan.Stripes == 0 {
		t.Fatalf("unexpected repair plan: %+v", plan)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	data[faw4HeaderSize+17] ^= 0x55
	if err := os.WriteFile(out, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(context.Background(), out, nil); err == nil {
		t.Fatal("Verify accepted corrupted payload")
	}
	plan, err = PreviewRepair(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if plan.RepairableSlices != 1 {
		t.Fatalf("repairable slices = %d, want 1", plan.RepairableSlices)
	}
	before, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PreviewRepair(context.Background(), out); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !equalBytes(before, after) {
		t.Fatal("repair preview modified archive")
	}
}

func TestVerifyEmptyArchiveReportsCompletion(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.Mkdir(src, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "empty.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "empty.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	if err := packFAW4(ctx, []string{src}, out, 1, nil); err != nil {
		t.Fatal(err)
	}
	var progress []int
	report, err := Verify(context.Background(), out, func(percent int, _ string) {
		progress = append(progress, percent)
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Stats.Blocks != 0 || report.BlocksChecked != 0 || report.FilesChecked != 1 || report.BytesChecked != 0 {
		t.Fatalf("unexpected empty verify report: %+v", report)
	}
	if len(progress) != 1 || progress[0] != 100 {
		t.Fatalf("empty verify progress = %v, want [100]", progress)
	}
}

func TestFormatCapabilitiesReturnsIndependentSlice(t *testing.T) {
	a := FormatCapabilities()
	b := FormatCapabilities()
	a.Codecs[0] = "changed"
	if b.Codecs[0] != "raw" || !b.Encryption || !b.Recovery || b.Version != 4 {
		t.Fatalf("capabilities leaked mutation: %+v", b)
	}
}

func TestFAW4SourceDetectsChangedAndReplacedVolume(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "archive.faw")
	if err := os.WriteFile(path, []byte("original archive bytes"), 0600); err != nil {
		t.Fatal(err)
	}

	src, err := openFAW4Source(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := src.ensureUnchanged(); err != nil {
		src.Close()
		t.Fatalf("fresh source changed: %v", err)
	}
	changedTime := src.infos[0].ModTime().Add(2 * time.Second)
	if err := os.Chtimes(path, changedTime, changedTime); err != nil {
		src.Close()
		t.Fatal(err)
	}
	if err := src.ensureUnchanged(); err == nil {
		src.Close()
		t.Fatal("descriptor metadata change was not detected")
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return
	}

	if err := os.WriteFile(path, []byte("same length replacement!!"), 0600); err != nil {
		t.Fatal(err)
	}
	src, err = openFAW4Source(path)
	if err != nil {
		t.Fatal(err)
	}
	replacement := filepath.Join(dir, "replacement")
	if err := os.WriteFile(replacement, []byte("same length replacement??"), 0600); err != nil {
		src.Close()
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		src.Close()
		t.Fatal(err)
	}
	if err := os.Rename(replacement, path); err != nil {
		src.Close()
		t.Fatal(err)
	}
	if err := src.ensureUnchanged(); err == nil {
		src.Close()
		t.Fatal("path replacement was not detected")
	}
	if err := src.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestInspectVerifyEncryptedAndCancelled(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(src, []byte(strings.Repeat("encrypted verify\n", 8192)), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "encrypted.faw")
	const password = "correct horse battery staple"
	packCtx := withFAW4Options(context.Background(), faw4Options{
		Codec:    "zstd",
		Password: password,
		KDF:      "legacy",
		NoSync:   true,
	})
	if err := packFAW4(packCtx, []string{src}, out, 1, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), out); !errors.Is(err, errArchivePasswordRequired) {
		t.Fatalf("Inspect without password error = %v", err)
	}
	wrong := withFAW4Options(context.Background(), faw4Options{Password: "wrong password"})
	if _, err := Verify(wrong, out, nil); !errors.Is(err, errWrongArchivePassword) {
		t.Fatalf("Verify wrong password error = %v", err)
	}
	readCtx := withFAW4Options(context.Background(), faw4Options{Password: password})
	report, err := Verify(readCtx, out, nil)
	if err != nil || report.FilesChecked != 1 {
		t.Fatalf("Verify encrypted report=%+v err=%v", report, err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	cancelled = withFAW4Options(cancelled, faw4Options{Password: password})
	if _, err := Verify(cancelled, out, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("Verify cancelled error = %v", err)
	}
}

func TestVerifyCancellationStopsPrefetchWorkers(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "large.bin")
	if err := os.WriteFile(src, faw4PseudoRandom(71, 12<<20), 0600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "cancel.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	if err := packFAW4(ctx, []string{src}, out, 1, nil); err != nil {
		t.Fatal(err)
	}
	base := runtime.NumGoroutine()
	for i := 0; i < 8; i++ {
		verifyCtx, cancel := context.WithCancel(context.Background())
		_, err := Verify(verifyCtx, out, func(percent int, _ string) {
			if percent > 0 {
				cancel()
			}
		})
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("iteration %d: cancellation error = %v", i, err)
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > base+6 && time.Now().Before(deadline) {
		runtime.Gosched()
		time.Sleep(10 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > base+6 {
		t.Fatalf("verify prefetch goroutine leak: before=%d after=%d", base, after)
	}
}

func TestPreviewRepairHonorsPreCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := PreviewRepair(ctx, filepath.Join(t.TempDir(), "missing.faw"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("PreviewRepair cancelled error = %v", err)
	}
}
