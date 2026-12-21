package engine

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"testing"
	"time"
)

func BenchmarkDecompressParallel4(b *testing.B) {
	data := metricData(4<<20, false)
	var arc bytes.Buffer
	if err := Compress(&arc, bytes.NewReader(data), Options{BlockSize: 1 << 20, Workers: 4}); err != nil {
		b.Fatal(err)
	}
	idx, err := OpenIndexed(bytes.NewReader(arc.Bytes()), int64(arc.Len()))
	if err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := idx.ReadAllParallel(io.Discard, 4); err != nil {
			b.Fatal(err)
		}
	}
}

func TestParallelReadMetrics(t *testing.T) {
	if os.Getenv("LAWO_METRICS") != "1" {
		t.Skip("set LAWO_METRICS=1 for one-shot metrics")
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{{"text", metricData(16<<20, false)}, {"random", metricData(16<<20, true)}} {
		var arc bytes.Buffer
		if err := Compress(&arc, bytes.NewReader(tc.data), Options{BlockSize: 1 << 20, Workers: 4}); err != nil {
			t.Fatal(err)
		}
		idx, err := OpenIndexed(bytes.NewReader(arc.Bytes()), int64(arc.Len()))
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range []int{1, 4, 8} {
			t0 := time.Now()
			n, err := idx.ReadAllParallel(io.Discard, w)
			if err != nil || n != uint64(len(tc.data)) {
				t.Fatalf("parallel %s w=%d err=%v n=%d", tc.name, w, err, n)
			}
			dur := time.Since(t0)
			fmt.Printf("parallel %s (16MiB, blocks=1MiB): workers=%d %.1f MB/s\n", tc.name, w, float64(len(tc.data))/(1<<20)/dur.Seconds())
		}
	}
}
