package engine

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

type cancelReadAt struct {
	ra     io.ReaderAt
	cancel context.CancelFunc
	armed  bool
}

func (c *cancelReadAt) ReadAt(p []byte, off int64) (int, error) {
	if c.armed && c.cancel != nil {
		c.armed = false
		c.cancel()
	}
	return c.ra.ReadAt(p, off)
}

func TestContextAwareIndexedAPIs(t *testing.T) {
	data := codecSamples()["mixed"]
	arc := compressToBytes(t, data, Options{BlockSize: 8192, Workers: 2, Level: LevelBalanced})
	ctx := context.Background()
	x, err := OpenIndexedContext(ctx, bytes.NewReader(arc), int64(len(arc)))
	if err != nil {
		t.Fatalf("OpenIndexedContext: %v", err)
	}
	if err := x.VerifyContext(ctx); err != nil {
		t.Fatalf("VerifyContext: %v", err)
	}
	if err := x.VerifyParallelContext(ctx, 4); err != nil {
		t.Fatalf("VerifyParallelContext: %v", err)
	}
	var out bytes.Buffer
	if err := x.ReadAllParallelContext(ctx, &out, 4); err != nil {
		t.Fatalf("ReadAllParallelContext: %v", err)
	}
	if !bytes.Equal(out.Bytes(), data) {
		t.Fatal("ReadAllParallelContext mismatch")
	}
	out.Reset()
	if _, err := x.ReadAllContext(ctx, &out); err != nil || !bytes.Equal(out.Bytes(), data) {
		t.Fatalf("ReadAllContext err=%v", err)
	}
	out.Reset()
	if _, err := x.ExtractContext(ctx, &out, 7000, 10000); err != nil || !bytes.Equal(out.Bytes(), data[7000:17000]) {
		t.Fatalf("ExtractContext err=%v", err)
	}
	blk, err := x.ReadBlockContext(ctx, 2)
	if err != nil || len(blk) == 0 {
		t.Fatalf("ReadBlockContext err=%v", err)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := OpenIndexedContext(cancelled, bytes.NewReader(arc), int64(len(arc))); !errors.Is(err, context.Canceled) {
		t.Fatalf("OpenIndexedContext cancelled = %v", err)
	}
	if _, err := x.ReadBlockContext(cancelled, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("ReadBlockContext cancelled = %v", err)
	}
	if err := x.VerifyContext(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("VerifyContext cancelled = %v", err)
	}
	if err := x.VerifyParallelContext(cancelled, 4); !errors.Is(err, context.Canceled) {
		t.Fatalf("VerifyParallelContext cancelled = %v", err)
	}
	if err := x.ReadAllParallelContext(cancelled, io.Discard, 4); !errors.Is(err, context.Canceled) {
		t.Fatalf("ReadAllParallelContext cancelled = %v", err)
	}
	if _, err := x.ExtractContext(cancelled, io.Discard, 0, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("ExtractContext cancelled = %v", err)
	}
}

func TestContextCancellationDuringRead(t *testing.T) {
	data := detBytes(40000, 77)
	arc := compressToBytes(t, data, Options{BlockSize: 4096, Workers: 2, Level: LevelFast})
	base := bytes.NewReader(arc)
	cctx, cancel := context.WithCancel(context.Background())
	cr := &cancelReadAt{ra: base, cancel: cancel, armed: true}
	if _, err := OpenIndexedContext(cctx, cr, int64(len(arc))); !errors.Is(err, context.Canceled) {
		t.Fatalf("OpenIndexedContext mid-read cancellation = %v", err)
	}
	x, err := OpenIndexed(base, int64(len(arc)))
	if err != nil {
		t.Fatal(err)
	}
	_ = x
	cctx, cancel = context.WithCancel(context.Background())
	cr = &cancelReadAt{ra: bytes.NewReader(arc), cancel: cancel}
	crx, err := OpenIndexed(cr, int64(len(arc)))
	if err != nil {
		t.Fatal(err)
	}
	cr.armed = true
	if _, err := crx.ReadBlockContext(cctx, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("ReadBlockContext mid-read cancellation = %v", err)
	}
}
