package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestFAW4BugfixLongPaths(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	deep := src
	for i := 0; i < 6; i++ {
		deep = filepath.Join(deep, fmt.Sprintf("segment_%02d_abcdefghijklmnopqrstuvwxyz012345", i))
	}
	if e := os.MkdirAll(deep, 0700); e != nil {
		t.Skipf("filesystem cannot create long test path: %v", e)
	}
	content := []byte("long-path-content-" + strings.Repeat("x", 5000))
	if e := os.WriteFile(filepath.Join(deep, "payload-with-a-long-name.bin"), content, 0600); e != nil {
		t.Skipf("filesystem cannot create long test file: %v", e)
	}
	out := filepath.Join(root, "long.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd"})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(root, "dest-long")
	if e := unpack(ctx, out, dest, nil); e != nil {
		t.Fatal(e)
	}
	rel, _ := filepath.Rel(src, filepath.Join(deep, "payload-with-a-long-name.bin"))
	got, e := os.ReadFile(filepath.Join(dest, "src", rel))
	if e != nil {
		t.Fatal(e)
	}
	if string(got) != string(content) {
		t.Fatal("long path content mismatch")
	}
}

func TestFAW4BugfixVolumePublishRollback(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	data := faw4PseudoRandom(77, 300<<10)
	os.WriteFile(filepath.Join(src, "vol.bin"), data, 0600)
	out := filepath.Join(root, "vol.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", VolumeSize: 64 << 10})
	faw4TestVolumePublishHook = func(i int) error {
		if i == 2 {
			return syscall.ENOSPC
		}
		return nil
	}
	defer func() { faw4TestVolumePublishHook = nil }()
	e := packFAW4(ctx, []string{src}, out, 1, nil)
	faw4TestVolumePublishHook = nil
	if !errors.Is(e, syscall.ENOSPC) {
		t.Fatalf("expected ENOSPC, got %v", e)
	}
	entries, _ := os.ReadDir(root)
	for _, en := range entries {
		if strings.HasPrefix(en.Name(), "vol.faw") || strings.HasPrefix(en.Name(), ".fawusk-") {
			t.Fatalf("leftover after failed volume publish: %s", en.Name())
		}
	}
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	if list, e := scanArchive(ctx, out, nil); e != nil || len(list) != 2 {
		t.Fatalf("repacked volumes unreadable: n=%d err=%v", len(list), e)
	}
}

func TestFAW4BugfixWriteFailuresAndCancelLeaks(t *testing.T) {
	root, src, want := faw4Fixture(t, 8<<10, 1500<<10)
	out := filepath.Join(root, "bug.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd"})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	oldLimit := faw4ExtractCacheLimit
	defer func() { faw4ExtractCacheLimit = oldLimit; faw4TestWriteHook = nil; faw4TestCreateHook = nil }()
	for _, lim := range []int64{oldLimit, 0} {
		faw4ExtractCacheLimit = lim
		var calls atomic.Int32
		faw4TestWriteHook = func() error {
			if calls.Add(1) == 3 {
				return syscall.ENOSPC
			}
			return nil
		}
		dest := filepath.Join(root, fmt.Sprintf("write-fail-%d", lim))
		e := unpack(ctx, out, dest, nil)
		faw4TestWriteHook = nil
		if !errors.Is(e, syscall.ENOSPC) {
			t.Fatalf("limit %d: expected ENOSPC, got %v", lim, e)
		}
		if _, se := os.Stat(dest); se == nil {
			t.Fatalf("limit %d: destination created after write failure", lim)
		}
		stages, _ := filepath.Glob(filepath.Join(root, ".fawusk-unpack-*"))
		if len(stages) != 0 {
			t.Fatalf("limit %d: leftover stages %v", lim, stages)
		}
		if e := unpack(ctx, out, dest, nil); e != nil {
			t.Fatal(e)
		}
		faw4CheckExtracted(t, dest, want)
	}
	faw4ExtractCacheLimit = oldLimit
	before := runtime.NumGoroutine()
	for i := 0; i < 12; i++ {
		//nolint:govet
		cctx, cancel := context.WithCancel(withFAW4Options(context.Background(), faw4Options{}))
		var once atomic.Bool
		faw4TestCreateHook = func(string) error {
			if once.CompareAndSwap(false, true) {
				cancel()
			}
			return nil
		}
		dest := filepath.Join(root, fmt.Sprintf("cancel-%d", i))
		e := unpack(cctx, out, dest, nil)
		faw4TestCreateHook = nil
		cancel()
		if !errors.Is(e, context.Canceled) {
			t.Fatalf("cancel iteration %d: got %v", i, e)
		}
		if _, se := os.Stat(dest); se == nil {
			t.Fatalf("cancel iteration %d: destination created", i)
		}
	}
	// Pre-canceled pack must not leave output or temps.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	badOut := filepath.Join(root, "cancelled.faw")
	if e := packFAW4(cctx, []string{src}, badOut, 1, nil); !errors.Is(e, context.Canceled) {
		t.Fatalf("pre-canceled pack: %v", e)
	}
	if _, se := os.Stat(badOut); se == nil {
		t.Fatal("pre-canceled pack created output")
	}
	if left, _ := filepath.Glob(filepath.Join(root, ".fawusk-*")); len(left) != 0 {
		t.Fatalf("pre-canceled pack left temps: %v", left)
	}
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > before+8 {
		t.Fatalf("goroutine leak after cancellations: before=%d after=%d", before, after)
	}
}

func TestFAW4BugfixEncryptionPasswords(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	data := []byte(strings.Repeat("secret-data-", 4000))
	os.WriteFile(filepath.Join(src, "secret.txt"), data, 0600)
	plainOut := filepath.Join(root, "plain.faw")
	if e := packFAW4(context.Background(), []string{src}, plainOut, 1, nil); e != nil {
		t.Fatal(e)
	}
	if archiveNeedsPassword(plainOut) {
		t.Fatal("empty password should produce an unencrypted archive")
	}
	pwds := []string{
		"Пароль-🔒-café-密码",
		strings.Repeat("a", 1024),
	}
	for i, pw := range pwds {
		out := filepath.Join(root, fmt.Sprintf("enc%d.faw", i))
		ctx := withFAW4Options(context.Background(), faw4Options{Password: pw, Codec: "zstd"})
		if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
			t.Fatalf("pack pwd %d: %v", i, e)
		}
		if !archiveNeedsPassword(out) {
			t.Fatalf("pwd %d: archive not encrypted", i)
		}
		wrongPw := "Wrong-" + pw
		if len(wrongPw) > faw4MaxPasswordLen {
			wrongPw = strings.Repeat("z", faw4MaxPasswordLen)
		}
		wrong := withFAW4Options(context.Background(), faw4Options{Password: wrongPw})
		if _, e := scanArchive(wrong, out, nil); !errors.Is(e, errWrongArchivePassword) {
			t.Fatalf("pwd %d wrong scan: %v", i, e)
		}
		dest := filepath.Join(root, fmt.Sprintf("enc-dest%d", i))
		if e := unpack(ctx, out, dest, nil); e != nil {
			t.Fatalf("unpack pwd %d: %v", i, e)
		}
		got, e := os.ReadFile(filepath.Join(dest, "src", "secret.txt"))
		if e != nil || string(got) != string(data) {
			t.Fatalf("pwd %d content mismatch: %v", i, e)
		}
	}
	tooLong := strings.Repeat("b", 1025)
	ctx := withFAW4Options(context.Background(), faw4Options{Password: tooLong})
	if e := packFAW4(ctx, []string{src}, filepath.Join(root, "toolong.faw"), 1, nil); e == nil {
		t.Fatal("1025-byte password accepted")
	}
}

func TestFAW4BugfixSmallRecoveryHeaderTrailerAndIdempotency(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	data := make([]byte, 100)
	for i := range data {
		data[i] = byte(i*7 + 3)
	}
	os.WriteFile(filepath.Join(src, "tiny.bin"), data, 0600)
	out := filepath.Join(root, "tiny.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 5})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	orig, _ := os.ReadFile(out)
	// Header corruption is inside the first protected slice and must be repaired
	// by auto-repair; repairing an already intact archive writes nothing.
	for name, mut := range map[string]func([]byte){
		"header": func(b []byte) { b[20] ^= 0xff },
		"data":   func(b []byte) { b[faw4HeaderSize+10] ^= 0xff },
	} {
		damaged := append([]byte(nil), orig...)
		mut(damaged)
		if e := os.WriteFile(out, damaged, 0600); e != nil {
			t.Fatal(e)
		}
		dest := filepath.Join(root, "dest-"+name)
		if e := unpack(ctx, out, dest, nil); e != nil {
			t.Fatalf("%s repair unpack: %v", name, e)
		}
		got, e := os.ReadFile(filepath.Join(dest, "src", "tiny.bin"))
		if e != nil || string(got) != string(data) {
			t.Fatalf("%s content mismatch: %v", name, e)
		}
		repaired, _ := os.ReadFile(out)
		if string(repaired) != string(orig) {
			t.Fatalf("%s: repair did not restore archive bytes", name)
		}
		fixed, e := faw4RepairArchive(ctx, out)
		if e != nil || fixed != 0 {
			t.Fatalf("%s second repair: fixed=%d err=%v", name, fixed, e)
		}
		if again, _ := os.ReadFile(out); string(again) != string(orig) {
			t.Fatalf("%s second repair modified archive", name)
		}
	}
	// Trailer corruption cannot be repaired and must not modify the archive.
	badTrailer := append([]byte(nil), orig...)
	badTrailer[len(badTrailer)-20] ^= 0xff
	os.WriteFile(out, badTrailer, 0600)
	if _, e := faw4RepairArchive(ctx, out); e == nil {
		t.Fatal("repair with corrupted trailer succeeded")
	}
	if after, _ := os.ReadFile(out); string(after) != string(badTrailer) {
		t.Fatal("failed trailer repair modified archive")
	}
}

func TestFAW4BugfixConcurrentAutoRepair(t *testing.T) {
	_, src, want := faw4Fixture(t, 8<<10, 1500<<10)
	work := t.TempDir()
	out := filepath.Join(work, "dmg.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 5})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	orig, _ := os.ReadFile(out)
	damaged := append([]byte(nil), orig...)
	off := len(damaged) / 2
	damaged[off] ^= 0xff
	if e := os.WriteFile(out, damaged, 0600); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			dest := filepath.Join(work, fmt.Sprintf("out-%d", i))
			errs <- unpack(ctx, out, dest, nil)
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatalf("concurrent auto-repair unpack: %v", e)
		}
	}
	for i := 0; i < 2; i++ {
		faw4CheckExtracted(t, filepath.Join(work, fmt.Sprintf("out-%d", i)), want)
	}
	repaired, _ := os.ReadFile(out)
	if string(repaired) != string(orig) {
		t.Fatal("concurrent repair did not restore original archive bytes")
	}
	if fixed, e := faw4RepairArchive(ctx, out); e != nil || fixed != 0 {
		t.Fatalf("idempotent repair: fixed=%d err=%v", fixed, e)
	}
}
