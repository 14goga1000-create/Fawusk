package engine

import (
	"bytes"
	"sync"
	"testing"
)

func zstdMixed4MiB() []byte {
	const size = 4 << 20
	const half = size / 2
	data := make([]byte, size)
	line := []byte("the quick brown fox jumps over the lazy dog 0123456789\n")
	for i := 0; i < half; i += len(line) {
		copy(data[i:], line)
	}
	x := uint32(0x12345678)
	for i := half; i < size; i++ {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		data[i] = byte(x)
	}
	return data
}

func zstdCompress4MiB(tb testing.TB, data []byte) []byte {
	tb.Helper()
	var buf bytes.Buffer
	w, err := NewZstdWriter(&buf, ZstdEncodeOptions{Level: ZstdFastest})
	if err != nil {
		tb.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		tb.Fatal(err)
	}
	if err := w.Close(); err != nil {
		tb.Fatal(err)
	}
	return buf.Bytes()
}

func TestZstdDecodeAllPoolConcurrent(t *testing.T) {
	data := zstdMixed4MiB()
	comp := zstdCompress4MiB(t, data)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dst := make([]byte, 0, len(data))
			for i := 0; i < 8; i++ {
				out, err := ZstdDecodeAll(comp, dst[:0], ZstdDecodeOptions{})
				if err != nil {
					errs <- err
					return
				}
				if !bytes.Equal(out, data) {
					errs <- errZstdMismatch
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

var errZstdMismatch = &zstdMismatchError{}

type zstdMismatchError struct{}

func (*zstdMismatchError) Error() string { return "zstd decoded data mismatch" }

func BenchmarkZstdDecodeAll4MiBMixed(b *testing.B) {
	data := zstdMixed4MiB()
	comp := zstdCompress4MiB(b, data)
	dst := make([]byte, 0, len(data))
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := ZstdDecodeAll(comp, dst[:0], ZstdDecodeOptions{})
		if err != nil || len(out) != len(data) {
			b.Fatal(err)
		}
	}
}

func BenchmarkZstdDecodeAll4MiBParallel(b *testing.B) {
	data := zstdMixed4MiB()
	comp := zstdCompress4MiB(b, data)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		dst := make([]byte, 0, len(data))
		for pb.Next() {
			out, err := ZstdDecodeAll(comp, dst[:0], ZstdDecodeOptions{})
			if err != nil || len(out) != len(data) {
				b.Fatal(err)
			}
		}
	})
}
