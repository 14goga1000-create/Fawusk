package av

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand"
	"testing"
	"time"
)

func TestEmptyAndCancelReaders(t *testing.T) {
	if _, err := ScanReader(context.Background(), InputReader{Name: "x.txt", Reader: zeroReader{}}, Options{}); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("zeroReader error = %v, want io.ErrNoProgress", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &cancelReader050{cancel: cancel, chunk: bytes.Repeat([]byte("a"), 4096)}
	if _, err := ScanReader(ctx, InputReader{Name: "x.txt", Reader: r}, Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("mid-stream cancel error = %v, want context.Canceled", err)
	}
	if r.reads < 2 || r.reads > 8 {
		t.Fatalf("unexpected reads before cancel: %d", r.reads)
	}
}

type zeroReader struct{}

func (zeroReader) Read([]byte) (int, error) { return 0, nil }

type cancelReader050 struct {
	cancel context.CancelFunc
	chunk  []byte
	reads  int
}

func (r *cancelReader050) Read(p []byte) (int, error) {
	r.reads++
	if r.reads == 3 {
		r.cancel()
	}
	if r.reads > 100 {
		return 0, io.EOF
	}
	return copy(p, r.chunk), nil
}

func TestMutatedValidFixturesNoPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(20261221))
	fixtures := []struct {
		name string
		data []byte
	}{
		{"f.pdf", v2TestPDFObjStmXFA()},
		{"f.doc", v2TestCFB("Sub AutoOpen()\nShell \"powershell -enc AAAA\"\nEnd Sub\n")},
		{"f.docm", v2TestDocmCFB()},
		{"f.exe", v2TestPE()},
		{"f.elf", v2TestELF()},
	}
	for _, fx := range fixtures {
		for i := 0; i < 24; i++ {
			mut := append([]byte(nil), fx.data...)
			switch i % 3 {
			case 0:
				if len(mut) > 0 {
					mut[rng.Intn(len(mut))] ^= byte(1 + rng.Intn(255))
				}
			case 1:
				if len(mut) > 4 {
					mut = mut[:rng.Intn(len(mut))]
				}
			case 2:
				extra := make([]byte, 1+rng.Intn(64))
				_, _ = rng.Read(extra)
				mut = append(mut, extra...)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			r, err := Scan(ctx, Input{Name: fx.name, Data: mut}, Options{})
			cancel()
			if err != nil {
				t.Fatalf("%s mutation %d: %v", fx.name, i, err)
			}
			if r.ReportVersion != 2 || !r.Complete || len(r.Files) != 1 || r.Stats == nil {
				t.Fatalf("%s mutation %d: malformed report", fx.name, i)
			}
		}
	}
}

// ITER050_3
