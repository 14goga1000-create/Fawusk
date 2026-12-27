package faw4

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func faw4SoakEnabled(t *testing.T) {
	t.Helper()
	if os.Getenv("FAW_FAW4_SOAK") != "1" {
		t.Skip("set FAW_FAW4_SOAK=1 to run FAW 4 soak tests")
	}
}

func faw4SoakSource(t *testing.T, root string, size int, seed uint64) (string, []byte) {
	t.Helper()
	src := filepath.Join(root, "src")
	if e := os.MkdirAll(filepath.Join(src, "data"), 0700); e != nil {
		t.Fatal(e)
	}
	data := make([]byte, size)
	x := seed | 1
	for i := range data {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		data[i] = byte(x)
	}
	if e := os.WriteFile(filepath.Join(src, "data", "blob.bin"), data, 0600); e != nil {
		t.Fatal(e)
	}
	return src, data
}

func TestFAW4SoakLargeStreaming(t *testing.T) {
	faw4SoakEnabled(t)
	root := t.TempDir()
	src := filepath.Join(root, "src-large")
	if e := os.MkdirAll(src, 0700); e != nil {
		t.Fatal(e)
	}
	const size = int64(256 << 20)
	f, e := os.Create(filepath.Join(src, "zeros.bin"))
	if e != nil {
		t.Fatal(e)
	}
	if e = f.Truncate(size); e != nil {
		f.Close()
		t.Fatal(e)
	}
	f.Close()
	out := filepath.Join(root, "large.faw")
	saveLimit := faw4ExtractCacheLimit
	faw4ExtractCacheLimit = 32 << 20
	defer func() { faw4ExtractCacheLimit = saveLimit }()
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	start := time.Now()
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	packTime := time.Since(start)
	dest := filepath.Join(root, "dest-large")
	start = time.Now()
	if e := unpack(ctx, out, dest, nil); e != nil {
		t.Fatal(e)
	}
	unpackTime := time.Since(start)
	got, e := os.Open(filepath.Join(dest, "src-large", "zeros.bin"))
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		n, er := got.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
		}
		if er != nil {
			break
		}
	}
	got.Close()
	want := sha256.New()
	zero := make([]byte, 1<<20)
	for i := 0; i < int(size)>>20; i++ {
		want.Write(zero)
	}
	if string(h.Sum(nil)) != string(want.Sum(nil)) {
		t.Fatal("large streaming unpack content mismatch")
	}
	st, e := os.Stat(filepath.Join(dest, "src-large", "zeros.bin"))
	if e != nil || st.Size() != size {
		t.Fatalf("large unpack size: %v err=%v", st, e)
	}
	t.Logf("SOAK large 256MiB pack=%v unpack=%v archive=%d", packTime, unpackTime, fileSize(out))
}

func fileSize(p string) int64 {
	st, _ := os.Stat(p)
	if st == nil {
		return 0
	}
	return st.Size()
}

func TestFAW4SoakManyVolumes(t *testing.T) {
	faw4SoakEnabled(t)
	root := t.TempDir()
	src, data := faw4SoakSource(t, root, 2<<20, 0x51a7)
	out := filepath.Join(root, "many.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", VolumeSize: 16 << 10, NoSync: true})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	vols, _ := filepath.Glob(out + ".[0-9][0-9][0-9]")
	if len(vols) < 128 {
		t.Fatalf("expected at least 128 volumes, got %d", len(vols))
	}
	list, e := scanArchive(ctx, out, nil)
	if e != nil || len(list) != 3 {
		t.Fatalf("scan many volumes: n=%d err=%v", len(list), e)
	}
	dest := filepath.Join(root, "dest-many")
	if e := unpack(ctx, out, dest, nil); e != nil {
		t.Fatal(e)
	}
	got, e := os.ReadFile(filepath.Join(dest, "src", "data", "blob.bin"))
	if e != nil {
		t.Fatal(e)
	}
	if sha256.Sum256(got) != sha256.Sum256(data) {
		t.Fatal("many volumes content mismatch")
	}
	t.Logf("SOAK many volumes: %d volumes, %d bytes", len(vols), len(data))
}

func TestFAW4SoakCyclesEncryptedRecoveryVolumes(t *testing.T) {
	faw4SoakEnabled(t)
	root := t.TempDir()
	src, data := faw4SoakSource(t, root, 512<<10, 0x9e37)
	wantHash := sha256.Sum256(data)
	baseG := runtime.NumGoroutine()
	for cycle := 0; cycle < 6; cycle++ {
		out := filepath.Join(root, "cyc"+string(rune('a'+cycle))+".faw")
		opts := faw4Options{Codec: "zstd", Password: "soak-pass-密码", RecoveryPercent: 5, VolumeSize: 40 << 10, NoSync: true}
		ctx := withFAW4Options(context.Background(), opts)
		if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
			t.Fatalf("cycle %d pack: %v", cycle, e)
		}
		wrong := withFAW4Options(context.Background(), faw4Options{Password: "wrong-pass"})
		if _, e := scanArchive(wrong, out, nil); !errors.Is(e, errWrongArchivePassword) {
			t.Fatalf("cycle %d wrong scan: %v", cycle, e)
		}
		destBad := filepath.Join(root, "bad"+string(rune('a'+cycle)))
		if e := unpack(wrong, out, destBad, nil); !errors.Is(e, errWrongArchivePassword) {
			t.Fatalf("cycle %d wrong unpack: %v", cycle, e)
		}
		if _, e := os.Stat(destBad); e == nil {
			t.Fatal("wrong password created destination")
		}
		dest := filepath.Join(root, "out"+string(rune('a'+cycle)))
		if e := unpack(ctx, out, dest, nil); e != nil {
			t.Fatalf("cycle %d unpack: %v", cycle, e)
		}
		got, e := os.ReadFile(filepath.Join(dest, "src", "data", "blob.bin"))
		if e != nil || sha256.Sum256(got) != wantHash {
			t.Fatalf("cycle %d content: %v", cycle, e)
		}
	}
	runtime.GC()
	time.Sleep(40 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > baseG+8 {
		t.Fatalf("goroutine leak: before=%d after=%d", baseG, after)
	}
	ents, _ := os.ReadDir(root)
	for _, en := range ents {
		if strings.HasPrefix(en.Name(), ".fawusk-") {
			t.Fatalf("leftover temp: %s", en.Name())
		}
	}
}

func TestFAW4VolumeCountLimitNoIntOverflow(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "too-many.faw")
	// > 4096 volumes is rejected before touching output or temp files; the
	// computation uses int64 so it behaves the same on 32-bit platforms.
	e := faw4PublishVolumes(context.Background(), filepath.Join(root, "missing.tmp"), out, 1, int64(faw4MaxVolumes)+1, nil, false)
	if e == nil {
		t.Fatal("expected too-many-volumes error")
	}
	if _, se := os.Stat(out); se == nil {
		t.Fatal("output created for rejected volume count")
	}
	// Also far beyond int32 range.
	if e := faw4PublishVolumes(context.Background(), filepath.Join(root, "missing.tmp"), out, 1, 1<<33, nil, false); e == nil {
		t.Fatal("expected too-many-volumes error for huge total")
	}
}
