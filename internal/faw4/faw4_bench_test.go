package faw4

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// BenchmarkFAW4DecodeLargeCatalogue tracks peak allocation pressure in the
// catalogue parser. The entry count stays below the format's name-byte limit.
func BenchmarkFAW4DecodeLargeCatalogue(b *testing.B) {
	const count = 12000
	cat := &faw4Catalogue{Entries: make([]faw4Entry, 0, count)}
	for i := 0; i < count; i++ {
		cat.Entries = append(cat.Entries, faw4Entry{archiveEntry: archiveEntry{
			Name:      fmt.Sprintf("f/%05d", i),
			SizeKnown: true,
		}})
	}
	raw, err := encodeFAW4Catalogue(cat)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(len(raw)), "catalogue-B")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := decodeFAW4Catalogue(raw, faw4BlockFast, false)
		if err != nil {
			b.Fatal(err)
		}
		if len(got.Entries) != count {
			b.Fatalf("entries=%d", len(got.Entries))
		}
	}
}

func faw4InspectBenchmarkArchive(b *testing.B) string {
	b.Helper()
	src := faw4PerfCorpus(b, 16<<20)
	out := filepath.Join(b.TempDir(), "inspect.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{
		Codec:           "zstd",
		NoSync:          true,
		RecoveryPercent: 5,
	})
	if err := packFAW4(ctx, []string{src}, out, 1, nil); err != nil {
		b.Fatal(err)
	}
	return out
}

func BenchmarkFAW4Inspect(b *testing.B) {
	out := faw4InspectBenchmarkArchive(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Inspect(context.Background(), out); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFAW4Verify(b *testing.B) {
	out := faw4InspectBenchmarkArchive(b)
	b.SetBytes(16 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Verify(context.Background(), out, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFAW4PreviewRepair(b *testing.B) {
	out := faw4InspectBenchmarkArchive(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := PreviewRepair(context.Background(), out); err != nil {
			b.Fatal(err)
		}
	}
}

func faw4PerfCorpus(b *testing.B, total int) string {
	b.Helper()
	dir := b.TempDir()
	src := filepath.Join(dir, "src")
	if e := os.MkdirAll(filepath.Join(src, "data"), 0700); e != nil {
		b.Fatal(e)
	}
	// Mixed corpus: ~45% compressible text, ~55% pseudorandom binary, plus
	// many small files to exercise catalogue and per-file overhead.
	textUnit := []byte("The quick brown fox jumps over the lazy dog. FAW 4 benchmark text 0123456789\n")
	randData := faw4PseudoRandom(0x9e3779b97f4a7c15, 2<<20)
	written := 0
	idx := 0
	for written < total {
		name := fmt.Sprintf("data/file_%04d.dat", idx)
		rem := total - written
		var data []byte
		switch idx % 3 {
		case 0:
			n := min(512<<10, rem)
			data = make([]byte, n)
			for off := 0; off < n; off += len(textUnit) {
				copy(data[off:], textUnit)
			}
		case 1:
			n := min(256<<10, rem)
			data = append([]byte(nil), randData[:n]...)
		default:
			n := min(512<<10, rem)
			data = make([]byte, n)
			for off := 0; off < n; off += len(textUnit) {
				copy(data[off:], textUnit)
			}
			copy(data[n/2:], randData[:min(256, len(randData))])
		}
		if e := os.WriteFile(filepath.Join(src, name), data, 0600); e != nil {
			b.Fatal(e)
		}
		written += len(data)
		idx++
	}
	for i := 0; i < 200; i++ {
		if e := os.WriteFile(filepath.Join(src, fmt.Sprintf("small_%03d.txt", i)), []byte(fmt.Sprintf("small file %d\n", i)), 0600); e != nil {
			b.Fatal(e)
		}
	}
	return src
}

// BenchmarkFAW4UnpackStreaming forces the streaming path (cache limit 0) on
// the same 32 MiB corpus to compare it against the cached path.
func BenchmarkFAW4UnpackStreaming(b *testing.B) {
	src := faw4PerfCorpus(b, 32<<20)
	root := b.TempDir()
	out := filepath.Join(root, "bench.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		b.Fatal(e)
	}
	oldLimit := faw4ExtractCacheLimit
	faw4ExtractCacheLimit = 0
	defer func() { faw4ExtractCacheLimit = oldLimit }()
	b.SetBytes(32 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dest := filepath.Join(root, fmt.Sprintf("out-%d", i))
		if e := walkFAW4(context.Background(), out, dest, nil, nil); e != nil {
			b.Fatal(e)
		}
	}
}

// BenchmarkFAW4LargeFile measures pack/unpack of one 16 MiB file.
func BenchmarkFAW4PackLargeFile(b *testing.B) {
	root := b.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	data := faw4PseudoRandom(0x1234567, 16<<20)
	if e := os.WriteFile(filepath.Join(src, "large.bin"), data, 0600); e != nil {
		b.Fatal(e)
	}
	b.SetBytes(16 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := filepath.Join(b.TempDir(), "bench.faw")
		ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
		if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkFAW4UnpackLargeFile(b *testing.B) {
	root := b.TempDir()
	src := filepath.Join(root, "src")
	os.MkdirAll(src, 0700)
	data := faw4PseudoRandom(0x1234567, 16<<20)
	if e := os.WriteFile(filepath.Join(src, "large.bin"), data, 0600); e != nil {
		b.Fatal(e)
	}
	out := filepath.Join(root, "bench.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		b.Fatal(e)
	}
	b.SetBytes(16 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dest := filepath.Join(root, fmt.Sprintf("out-%d", i))
		if e := walkFAW4(context.Background(), out, dest, nil, nil); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkFAW4KDF(b *testing.B) {
	salt := make([]byte, 16)
	for i := range salt {
		salt[i] = byte(i + 1)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, e := faw4DeriveKey("benchmark-password", salt, faw4KDFIterations); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkFAW4KDFScrypt(b *testing.B) {
	salt := make([]byte, 16)
	for i := range salt {
		salt[i] = byte(i + 1)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, e := faw4ScryptKey("benchmark-password", salt, faw4ScryptLogN, faw4ScryptR, faw4ScryptP, 32); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkFAW4PackSync(b *testing.B) {
	src := faw4PerfCorpus(b, 32<<20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := filepath.Join(b.TempDir(), "sync.faw")
		ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd"})
		if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkFAW4Pack(b *testing.B) {
	src := faw4PerfCorpus(b, 32<<20)
	b.SetBytes(32 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := filepath.Join(b.TempDir(), "bench.faw")
		ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
		if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkFAW4PackRecovery(b *testing.B) {
	src := faw4PerfCorpus(b, 32<<20)
	b.SetBytes(32 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := filepath.Join(b.TempDir(), "bench.faw")
		ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true, RecoveryPercent: 5})
		if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkFAW4Unpack(b *testing.B) {
	src := faw4PerfCorpus(b, 32<<20)
	root := b.TempDir()
	out := filepath.Join(root, "bench.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		b.Fatal(e)
	}
	if _, e := os.ReadFile(out); e != nil {
		b.Fatal(e)
	}
	b.SetBytes(32 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dest := filepath.Join(root, fmt.Sprintf("out-%d", i))
		if e := walkFAW4(context.Background(), out, dest, nil, nil); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkFAW4UnpackRecovery(b *testing.B) {
	src := faw4PerfCorpus(b, 32<<20)
	root := b.TempDir()
	out := filepath.Join(root, "bench.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true, RecoveryPercent: 5})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		b.Fatal(e)
	}
	b.SetBytes(32 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dest := filepath.Join(root, fmt.Sprintf("out-%d", i))
		if e := walkFAW4(context.Background(), out, dest, nil, nil); e != nil {
			b.Fatal(e)
		}
	}
}

// BenchmarkFAW4UnpackCompare alternates serial block decoding and the
// bounded parallel read-ahead on the same packed archive, reporting ms/op
// for each mode under identical machine load.
func BenchmarkFAW4UnpackCompare(b *testing.B) {
	src := faw4PerfCorpus(b, 32<<20)
	root := b.TempDir()
	out := filepath.Join(root, "bench.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		b.Fatal(e)
	}
	if _, e := os.ReadFile(out); e != nil {
		b.Fatal(e)
	}
	b.SetBytes(32 << 20)
	b.ResetTimer()
	var serial, parallel time.Duration
	run := func(name string, i int, parallelMode bool) time.Duration {
		faw4PrefetchEnabled = parallelMode
		dest := filepath.Join(root, fmt.Sprintf("%s-%d", name, i))
		start := time.Now()
		if e := walkFAW4(context.Background(), out, dest, nil, nil); e != nil {
			b.Fatal(e)
		}
		return time.Since(start)
	}
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			serial += run("serial", i, false)
			parallel += run("parallel", i, true)
		} else {
			parallel += run("parallel", i, true)
			serial += run("serial", i, false)
		}
	}
	faw4PrefetchEnabled = true
	b.StopTimer()
	b.ReportMetric(float64(serial.Milliseconds())/float64(b.N), "serial-ms/op")
	b.ReportMetric(float64(parallel.Milliseconds())/float64(b.N), "parallel-ms/op")
}

func BenchmarkFAW4PackEncrypted(b *testing.B) {
	src := faw4PerfCorpus(b, 32<<20)
	b.SetBytes(32 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := filepath.Join(b.TempDir(), "bench.faw")
		ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true, Password: "bench-pass"})
		if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
			b.Fatal(e)
		}
	}
}

func BenchmarkFAW4UnpackEncrypted(b *testing.B) {
	src := faw4PerfCorpus(b, 32<<20)
	root := b.TempDir()
	out := filepath.Join(root, "bench.faw")
	ctx := withFAW4Options(context.Background(), faw4Options{Codec: "zstd", NoSync: true, Password: "bench-pass"})
	if e := packFAW4(ctx, []string{src}, out, 1, nil); e != nil {
		b.Fatal(e)
	}
	b.SetBytes(32 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		dest := filepath.Join(root, fmt.Sprintf("out-%d", i))
		if e := walkFAW4(ctx, out, dest, nil, nil); e != nil {
			b.Fatal(e)
		}
	}
}
