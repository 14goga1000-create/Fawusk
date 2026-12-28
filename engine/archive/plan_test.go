package archive

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlanFileDir(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "a.txt"), []byte("12345"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "b.txt"), []byte("abcdef"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := Plan([]string{d}, Options{})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if r.Files != 2 || r.Dirs < 1 || r.Entries != r.Files+r.Dirs || r.TotalSize != 11 {
		t.Fatalf("unexpected plan: %+v", r)
	}
}

func TestPlanSizeAccumulatorOverflow(t *testing.T) {
	current, ok := addPlanFileSize(^uint64(0)-1, 2, ^uint64(0))
	if ok || current != ^uint64(0)-1 {
		t.Fatalf("unexpected overflow result: current=%d ok=%v", current, ok)
	}
	if total, ok := addPlanFileSize(10, 5, 15); !ok || total != 15 {
		t.Fatalf("unexpected exact result: total=%d ok=%v", total, ok)
	}
}

func TestPlanLimit(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "a"), []byte("1234"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Plan([]string{filepath.Join(d, "a")}, Options{MaxTotalSize: 3}); err != ErrLimit {
		t.Fatalf("limit err=%v", err)
	}
}
