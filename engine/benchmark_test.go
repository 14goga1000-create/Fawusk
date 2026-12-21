package engine

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"testing"
	"time"
)

func metricData(n int, random bool) []byte {
	if random {
		return detBytes(n, 0xC0FFEE)
	}
	pat := []byte("Fawusk Engine 0.1 benchmark line: the quick brown fox jumps over the lazy archive 0123456789.\n")
	out := make([]byte, n)
	for i := 0; i < n; i++ {
		out[i] = pat[i%len(pat)]
	}
	return out
}

func BenchmarkEncodeFE1(b *testing.B) {
	data := metricData(1<<20, false)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = EncodeBlock(data, LevelBalanced)
	}
}

func BenchmarkDecodeFE1(b *testing.B) {
	data := metricData(1<<20, false)
	enc := EncodeBlock(data, LevelBalanced)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := DecodeBlock(len(data), enc); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCompressContainer(b *testing.B) {
	data := metricData(4<<20, false)
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := Compress(io.Discard, bytes.NewReader(data), Options{BlockSize: 1 << 20, Workers: 4}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDecompressContainer(b *testing.B) {
	data := metricData(4<<20, false)
	var arc bytes.Buffer
	if err := Compress(&arc, bytes.NewReader(data), Options{BlockSize: 1 << 20, Workers: 4}); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(len(data)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := Decompress(io.Discard, bytes.NewReader(arc.Bytes())); err != nil {
			b.Fatal(err)
		}
	}
}

func TestEngineMetrics(t *testing.T) {
	if os.Getenv("LAWO_METRICS") != "1" {
		t.Skip("set LAWO_METRICS=1 for one-shot metrics")
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{{"text", metricData(4<<20, false)}, {"random", metricData(4<<20, true)}} {
		for _, lv := range []Level{LevelFast, LevelBalanced, LevelBest} {
			t0 := time.Now()
			enc := EncodeBlock(tc.data, lv)
			ed := time.Since(t0)
			t1 := time.Now()
			dec, err := DecodeBlock(len(tc.data), enc)
			dd := time.Since(t1)
			if err != nil || !bytes.Equal(dec, tc.data) {
				t.Fatalf("%s/%s roundtrip failed: %v", tc.name, lv, err)
			}
			ratio := float64(len(enc)) * 100 / float64(len(tc.data))
			fmt.Printf("codec %s/%s: ratio=%.2f%% encode=%.1f MB/s decode=%.1f MB/s\n", tc.name, lv, ratio, float64(len(tc.data))/(1<<20)/ed.Seconds(), float64(len(tc.data))/(1<<20)/dd.Seconds())
		}
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{{"text", metricData(16<<20, false)}, {"random", metricData(16<<20, true)}} {
		var arc bytes.Buffer
		t0 := time.Now()
		if err := Compress(&arc, bytes.NewReader(tc.data), Options{BlockSize: 1 << 20, Workers: 4}); err != nil {
			t.Fatal(err)
		}
		cd := time.Since(t0)
		t1 := time.Now()
		if err := Decompress(io.Discard, bytes.NewReader(arc.Bytes())); err != nil {
			t.Fatal(err)
		}
		dd := time.Since(t1)
		ratio := float64(arc.Len()) * 100 / float64(len(tc.data))
		fmt.Printf("container %s (16MiB, blocks=1MiB, workers=4): ratio=%.2f%% compress=%.1f MB/s decompress=%.1f MB/s\n", tc.name, ratio, float64(len(tc.data))/(1<<20)/cd.Seconds(), float64(len(tc.data))/(1<<20)/dd.Seconds())
	}
}
