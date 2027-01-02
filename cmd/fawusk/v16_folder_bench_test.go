package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func benchFileCount() int {
	if v := os.Getenv("FAW_BENCH_FILES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return 3000
}

func makeBenchFiles(b *testing.B, root string, count int, subdirs int) {
	b.Helper()
	if err := os.MkdirAll(root, 0o755); err != nil {
		b.Fatal(err)
	}
	if subdirs < 1 {
		subdirs = 1
	}
	if subdirs <= 1 {
		for i := 0; i < count; i++ {
			name := filepath.Join(root, fmt.Sprintf("file_%06d.txt", i))
			if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
				b.Fatal(err)
			}
		}
		return
	}
	for i := 0; i < subdirs; i++ {
		if err := os.MkdirAll(filepath.Join(root, fmt.Sprintf("dir_%02d", i)), 0o755); err != nil {
			b.Fatal(err)
		}
	}
	for i := 0; i < count; i++ {
		dir := filepath.Join(root, fmt.Sprintf("dir_%02d", i%subdirs))
		name := filepath.Join(dir, fmt.Sprintf("file_%06d.txt", i))
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkV16ReadFolder(b *testing.B) {
	n := benchFileCount()
	dir := b.TempDir()
	makeBenchFiles(b, dir, n, 1)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		rows, err := readFolder(ctx, dir, nil)
		elapsed := time.Since(start)
		if err != nil {
			b.Fatal(err)
		}
		if len(rows) != n {
			b.Fatalf("readFolder rows=%d want %d", len(rows), n+1)
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/1e6, "ms/op")
		b.ReportMetric(float64(n), "files")
	}
}

func BenchmarkV16UIFSListing(b *testing.B) {
	n := benchFileCount()
	dir := b.TempDir()
	makeBenchFiles(b, dir, n, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		list, err := uiFSListing(dir)
		elapsed := time.Since(start)
		if err != nil {
			b.Fatal(err)
		}
		if len(list.Entries) != n {
			b.Fatalf("uiFSListing entries=%d want %d", len(list.Entries), n+1)
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/1e6, "ms/op")
		b.ReportMetric(float64(n), "files")
	}
}

func BenchmarkV16PlanFolder(b *testing.B) {
	n := benchFileCount()
	base := b.TempDir()
	src := filepath.Join(base, "src")
	out := filepath.Join(base, "out.faw")
	subdirs := 20
	if n < subdirs {
		subdirs = n
	}
	makeBenchFiles(b, src, n, subdirs)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		items, total, err := plan(ctx, []string{src}, out)
		elapsed := time.Since(start)
		if err != nil {
			b.Fatal(err)
		}
		if len(items) != n+subdirs+1 {
			b.Fatalf("plan items=%d want %d", len(items), n+subdirs+1)
		}
		if total < 0 {
			b.Fatal("negative total")
		}
		b.ReportMetric(float64(elapsed.Nanoseconds())/1e6, "ms/op")
		b.ReportMetric(float64(n), "files")
	}
}
