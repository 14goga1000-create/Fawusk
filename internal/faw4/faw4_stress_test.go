package faw4

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func faw4TestLeftoverStages(t *testing.T, parent string) {
	t.Helper()
	entries, e := os.ReadDir(parent)
	if e != nil {
		return
	}
	for _, en := range entries {
		n := en.Name()
		if strings.HasPrefix(n, ".fawusk-unpack-") {
			t.Fatalf("leftover staging dir: %s", n)
		}
		if strings.HasPrefix(n, ".fawusk-") && filepath.Ext(n) == ".tmp" {
			t.Fatalf("leftover temp file: %s", n)
		}
	}
}

func TestFAW4StressLargeCachedAndStreaming(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if e := os.MkdirAll(src, 0700); e != nil {
		t.Fatal(e)
	}
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd"})

	// 6 MiB file in the cached path: spans blocks and uses zero-copy segments.
	bigCached := bytes.Repeat([]byte("0123456789abcdef-FAW4-cached-"), 1<<16)
	bigCached = append(bigCached, bytes.Repeat([]byte{0xa5}, 1<<20)...)
	if e := os.WriteFile(filepath.Join(src, "cached.bin"), bigCached, 0600); e != nil {
		t.Fatal(e)
	}
	outC := filepath.Join(root, "cached.faw")
	if e := packFAW4(ctx, []string{filepath.Join(src, "cached.bin")}, outC, 1, nil); e != nil {
		t.Fatal(e)
	}
	destC := filepath.Join(root, "dest-cached")
	if e := unpack(ctx, outC, destC, nil); e != nil {
		t.Fatal(e)
	}
	gotC, e := os.ReadFile(filepath.Join(destC, "cached.bin"))
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(gotC, bigCached) {
		t.Fatal("cached large file differs")
	}

	// 64 MiB + 1 byte archive must take the streaming path (> cache limit).
	oldCacheLimit := faw4ExtractCacheLimit
	faw4ExtractCacheLimit = 32 << 20
	defer func() { faw4ExtractCacheLimit = oldCacheLimit }()
	srcS := filepath.Join(root, "src-stream")
	if e := os.MkdirAll(srcS, 0700); e != nil {
		t.Fatal(e)
	}
	const bigSize = (64 << 20) + 1
	f, e := os.Create(filepath.Join(srcS, "big.bin"))
	if e != nil {
		t.Fatal(e)
	}
	hWant := sha256.New()
	chunk := make([]byte, 1<<20)
	for off := 0; off < bigSize; {
		n := bigSize - off
		if n > len(chunk) {
			n = len(chunk)
		}
		for i := 0; i < n; i++ {
			chunk[i] = byte(off >> 20)
		}
		if _, e := f.Write(chunk[:n]); e != nil {
			t.Fatal(e)
		}
		hWant.Write(chunk[:n])
		off += n
	}
	if e := f.Close(); e != nil {
		t.Fatal(e)
	}
	outS := filepath.Join(root, "stream.faw")
	if e := packFAW4(ctx, []string{srcS}, outS, 1, nil); e != nil {
		t.Fatal(e)
	}
	so, e := openFAW4Source(outS)
	if e != nil {
		t.Fatal(e)
	}
	pr, e := readFAW4Parsed(ctx, so, "")
	so.Close()
	if e != nil {
		t.Fatal(e)
	}
	if pr.cat.Total != bigSize {
		t.Fatalf("archive raw total %d, want %d", pr.cat.Total, bigSize)
	}
	if faw4CacheAllExtractEnabled(pr) {
		t.Fatal("archive should use streaming path")
	}
	destS := filepath.Join(root, "dest-stream")
	st := time.Now()
	if e := unpack(ctx, outS, destS, nil); e != nil {
		t.Fatal(e)
	}
	of, e := os.Open(filepath.Join(destS, "src-stream", "big.bin"))
	if e != nil {
		t.Fatal(e)
	}
	ho := sha256.New()
	if _, e := io.Copy(ho, of); e != nil {
		of.Close()
		t.Fatal(e)
	}
	of.Close()
	if !bytes.Equal(ho.Sum(nil), hWant.Sum(nil)) {
		t.Fatal("streaming large file hash differs")
	}
	t.Logf("streaming 64MiB extraction: %v", time.Since(st))
	faw4TestLeftoverStages(t, root)
}

func TestFAW4StressManyFiles(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	want := make(map[string][]byte, 2000)
	const count = 2000
	for i := 0; i < count; i++ {
		rel := filepath.Join(fmt.Sprintf("d%02d", i%20), fmt.Sprintf("f%04d.txt", i))
		data := []byte(fmt.Sprintf("file %d content %x\n", i, i*7919))
		p := filepath.Join(src, rel)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, data, 0600); e != nil {
			t.Fatal(e)
		}
		want[filepath.ToSlash(rel)] = data
	}
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd"})
	out := filepath.Join(root, "many.faw")
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(root, "dest")
	if e := unpack(ctx, out, dest, nil); e != nil {
		t.Fatal(e)
	}
	faw4CheckExtracted(t, dest, want)
	faw4TestLeftoverStages(t, root)
}

func TestFAW4StressWriterFailureAndCancel(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	for i := 0; i < 12; i++ {
		if e := os.WriteFile(filepath.Join(src, fmt.Sprintf("f%02d.dat", i)), bytes.Repeat([]byte{byte(i + 1)}, 64<<10), 0600); e != nil {
			t.Fatal(e)
		}
	}
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd"})
	out := filepath.Join(root, "a.faw")
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	for _, cacheLim := range []int64{64 << 20, 0} {
		old := faw4ExtractCacheLimit
		faw4ExtractCacheLimit = cacheLim
		var n atomic.Int32
		faw4TestCreateHook = func(string) error {
			if n.Add(1) == 4 {
				return syscall.ENOSPC
			}
			return nil
		}
		dest := filepath.Join(root, fmt.Sprintf("fail-%d", cacheLim))
		e := unpack(ctx, out, dest, nil)
		faw4TestCreateHook = nil
		if e == nil || !errors.Is(e, syscall.ENOSPC) {
			t.Fatalf("cacheLim=%d: err=%v, want ENOSPC", cacheLim, e)
		}
		if _, se := os.Stat(dest); se == nil {
			t.Fatalf("cacheLim=%d: destination created after failure", cacheLim)
		}
		faw4TestLeftoverStages(t, root)
		faw4ExtractCacheLimit = old
	}

	// Cancel in the middle of extraction via the create hook.
	old := faw4ExtractCacheLimit
	faw4ExtractCacheLimit = 64 << 20
	cctx, cancel := context.WithCancel(ctx)
	var n atomic.Int32
	faw4TestCreateHook = func(string) error {
		if n.Add(1) == 3 {
			cancel()
		}
		return nil
	}
	dest := filepath.Join(root, "cancel-dest")
	e := unpack(cctx, out, dest, nil)
	faw4TestCreateHook = nil
	cancel()
	faw4ExtractCacheLimit = old
	if e == nil || !errors.Is(e, context.Canceled) {
		t.Fatalf("canceled extraction err=%v, want context.Canceled", e)
	}
	if _, se := os.Stat(dest); se == nil {
		t.Fatal("destination created after canceled extraction")
	}
	faw4TestLeftoverStages(t, root)

	// Pre-canceled pack and pack canceled while a temp archive exists.
	pctx, pcancel := context.WithCancel(ctx)
	pcancel()
	if e := packFAW4(pctx, []string{src}, filepath.Join(root, "pre.faw"), 1, nil); !errors.Is(e, context.Canceled) {
		t.Fatalf("pre-canceled pack err=%v", e)
	}
	sparseSrc := filepath.Join(root, "sparse-src")
	os.MkdirAll(sparseSrc, 0700)
	sf, e := os.Create(filepath.Join(sparseSrc, "zeros.bin"))
	if e != nil {
		t.Fatal(e)
	}
	if e := sf.Truncate(32 << 20); e != nil {
		t.Fatal(e)
	}
	sf.Close()
	mctx, mcancel := context.WithCancel(ctx)
	mpOut := filepath.Join(root, "mid.faw")
	stop := make(chan struct{})
	seen := make(chan struct{}, 1)
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(time.Millisecond):
				entries, _ := os.ReadDir(root)
				for _, en := range entries {
					if len(en.Name()) >= 9 && en.Name()[:9] == ".fawusk-" && filepath.Ext(en.Name()) == ".tmp" {
						select {
						case seen <- struct{}{}:
						default:
						}
						mcancel()
						return
					}
				}
			}
		}
	}()
	e = packFAW4(mctx, []string{sparseSrc}, mpOut, 1, nil)
	close(stop)
	mcancel()
	if !errors.Is(e, context.Canceled) {
		// It could finish before cancellation on an extremely fast machine;
		// only accept that if the output is a complete archive.
		if e != nil {
			t.Fatalf("mid-canceled pack err=%v", e)
		}
		if _, se := os.Stat(mpOut); se != nil {
			t.Fatalf("pack error=%v and output missing", e)
		}
	}
	if _, se := os.Stat(mpOut); e != nil && se == nil {
		t.Fatal("canceled pack produced output")
	}
	faw4TestLeftoverStages(t, root)
}

func TestFAW4StressConcurrentExtraction(t *testing.T) {
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd"})
	root := t.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	want := make(map[string][]byte)
	for i := 0; i < 24; i++ {
		data := bytes.Repeat([]byte(fmt.Sprintf("c%02d-", i)), 20000+i*137)
		name := fmt.Sprintf("f%02d.bin", i)
		if e := os.WriteFile(filepath.Join(src, name), data, 0600); e != nil {
			t.Fatal(e)
		}
		want[name] = data
	}
	out := filepath.Join(root, "c.faw")
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	const n = 4
	errs := make([]error, n)
	dests := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		dests[i] = filepath.Join(root, fmt.Sprintf("dest-%d", i))
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = unpack(ctx, out, dests[i], nil)
		}(i)
	}
	wg.Wait()
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("concurrent unpack %d: %v", i, errs[i])
		}
		faw4CheckExtracted(t, dests[i], want)
	}
}

func TestFAW4StressTruncatedVolumes(t *testing.T) {
	root, src, want := faw4Fixture(t, 8<<10, 300<<10)
	out := filepath.Join(root, "vol.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", RecoveryPercent: 2, VolumeSize: 64 << 10})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		t.Fatal(e)
	}
	matches, _ := filepath.Glob(out + ".[0-9][0-9][0-9]")
	if len(matches) < 3 {
		t.Fatalf("expected volume set, got %v", matches)
	}
	orig := make(map[string][]byte, len(matches))
	for _, p := range matches {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		orig[p] = b
	}
	restore := func() {
		for p, b := range orig {
			if e := os.WriteFile(p, b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	defer restore()
	for _, idx := range []int{0, len(matches) / 2, len(matches) - 1} {
		p := matches[idx]
		b := orig[p]
		if e := os.WriteFile(p, b[:len(b)/2], 0600); e != nil {
			t.Fatal(e)
		}
		dest := filepath.Join(root, fmt.Sprintf("trunc-dest-%d", idx))
		if e := unpack(ctx, out, dest, nil); e == nil {
			t.Fatalf("truncated volume %d unpacked", idx)
		}
		if _, e := os.Stat(dest); e == nil {
			t.Fatalf("truncated volume %d left dest", idx)
		}
		after, _ := os.ReadFile(p)
		if !bytes.Equal(after, b[:len(b)/2]) {
			t.Fatalf("failed unpack modified truncated volume %d", idx)
		}
		restore()
	}
	dest := filepath.Join(root, "ok-dest")
	if e := unpack(ctx, out, dest, nil); e != nil {
		t.Fatalf("restored volumes unpack: %v", e)
	}
	faw4CheckExtracted(t, dest, want)
	faw4TestLeftoverStages(t, root)
}
