package facade

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectAndVerify(t *testing.T) {
	dir, err := os.MkdirTemp("", "faw-inspect")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(src, []byte("hello clean notes"), 0600); err != nil {
		t.Fatal(err)
	}
	eng := Default()
	ctx := context.Background()
	rep, err := eng.Inspect(ctx, src)
	if err != nil || rep.Format.Kind != KindText || rep.Files != 0 || rep.TotalSize != 0 || rep.Size == 0 {
		t.Fatalf("inspect text: rep=%+v err=%v", rep, err)
	}
	if _, err := eng.Verify(ctx, src); !errors.Is(err, ErrNotArchiveContainer) {
		t.Fatalf("verify text: %v", err)
	}
	var buf bytes.Buffer
	if err := eng.Pack(&buf, []string{src}); err != nil {
		t.Fatal(err)
	}
	arc := filepath.Join(dir, "out.fawarc")
	if err := os.WriteFile(arc, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	irep, err := eng.Inspect(ctx, arc)
	if err != nil || irep.Format.Kind != KindFAWARC || irep.Files < 1 || irep.TotalSize == 0 {
		t.Fatalf("inspect fawarc: rep=%+v err=%v", irep, err)
	}
	vrep, err := eng.Verify(ctx, arc)
	if err != nil || !vrep.Verified || vrep.Entries < 1 {
		t.Fatalf("verify fawarc: rep=%+v err=%v", vrep, err)
	}
	if _, err := eng.InspectWithOptions(ctx, arc, InspectOptions{MaxTotalBytes: 1}); !errors.Is(err, ErrInspectLimit) {
		t.Fatalf("inspect limit: %v", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := eng.Inspect(cctx, arc); err == nil {
		t.Fatal("inspect canceled ctx succeeded")
	}
}
