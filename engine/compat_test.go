package engine

import (
	"bytes"
	"errors"
	"os"
	"testing"
)

func TestV01GoldenCompatibility(t *testing.T) {
	sample, err := os.ReadFile("testdata/v01_sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile("testdata/v01_golden.feng")
	if err != nil {
		t.Fatal(err)
	}
	got := decompressBytes(t, golden)
	if !bytes.Equal(got, sample) {
		t.Fatal("v0.1 golden archive decoded to different bytes")
	}
	x, err := OpenIndexed(bytes.NewReader(golden), int64(len(golden)))
	if err != nil {
		t.Fatal(err)
	}
	if err := x.Verify(); err != nil {
		t.Fatalf("golden Verify: %v", err)
	}
	if err := x.VerifyParallel(0); err != nil {
		t.Fatalf("golden VerifyParallel: %v", err)
	}
	if x.BlockCount() != 8 {
		t.Fatalf("golden blocks = %d, want 8", x.BlockCount())
	}
	// 0.2 must still produce the exact 0.1 bitstream for identical options.
	arc := compressToBytes(t, sample, Options{BlockSize: 4096, Workers: 1, Level: LevelBalanced})
	if !bytes.Equal(arc, golden) {
		t.Fatalf("0.2 re-encoding changed the v0.1 bitstream (%d vs %d bytes)", len(arc), len(golden))
	}
}

type failWriter struct {
	limit   int
	written int
	err     error
}

func (f *failWriter) Write(p []byte) (int, error) {
	if f.written+len(p) > f.limit {
		n := 0
		if f.limit > f.written {
			n = f.limit - f.written
		}
		f.written += n
		return n, f.err
	}
	f.written += len(p)
	return len(p), nil
}

func TestParallelDecode(t *testing.T) {
	data := codecSamples()["mixed"]
	arc := compressToBytes(t, data, Options{BlockSize: 8192, Workers: 3, Level: LevelBest})
	x, err := OpenIndexed(bytes.NewReader(arc), int64(len(arc)))
	if err != nil {
		t.Fatal(err)
	}
	for _, workers := range []int{0, 1, 2, 4, 8, 64} {
		var buf bytes.Buffer
		n, err := x.ReadAllParallel(&buf, workers)
		if err != nil || n != uint64(len(data)) || !bytes.Equal(buf.Bytes(), data) {
			t.Fatalf("ReadAllParallel workers=%d n=%d err=%v", workers, n, err)
		}
		if err := x.VerifyParallel(workers); err != nil {
			t.Fatalf("VerifyParallel workers=%d: %v", workers, err)
		}
	}
	if err := x.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	// Writer failure must surface.
	sentinel := errors.New("write stopped")
	fw := &failWriter{limit: 5000, err: sentinel}
	if _, err := x.ReadAllParallel(fw, 4); !errors.Is(err, sentinel) {
		t.Fatalf("ReadAllParallel writer error = %v, want sentinel", err)
	}
	if _, err := x.ReadAllParallel(nil, 4); err == nil {
		t.Fatal("expected nil writer error")
	}
}

func FuzzOpenIndexed(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("not an archive"))
	if golden, err := os.ReadFile("testdata/v01_golden.feng"); err == nil {
		f.Add(golden)
		f.Add(golden[:64])
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		x, err := OpenIndexed(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		_ = x.VerifyParallel(0)
		_, _ = x.Extract(&bytes.Buffer{}, 0, 16)
	})
}
