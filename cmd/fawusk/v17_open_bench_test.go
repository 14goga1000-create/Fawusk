package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func BenchmarkV17HashArchive(b *testing.B) {
	mb := 64
	if v, err := strconv.Atoi(os.Getenv("FAW_BENCH_OPEN_MB")); err == nil && v > 0 {
		mb = v
	}
	p := filepath.Join(b.TempDir(), "open_bench.bin")
	f, err := os.Create(p)
	if err != nil {
		b.Fatal(err)
	}
	if err := f.Truncate(int64(mb) << 20); err != nil {
		f.Close()
		b.Fatal(err)
	}
	f.Close()
	total := time.Duration(0)
	for i := 0; i < b.N; i++ {
		start := time.Now()
		sum, n, err := hashArchive(context.Background(), p)
		total += time.Since(start)
		if err != nil || len(sum) != 64 || n != int64(mb)<<20 {
			b.Fatalf("hashArchive sum=%q n=%d err=%v", sum, n, err)
		}
	}
	b.ReportMetric(float64(total.Nanoseconds())/1e6/float64(b.N), "ms/op")
	b.Logf("HashArchive %d MiB=%.2f ms", mb, float64(total.Nanoseconds())/1e6/float64(b.N))
}
