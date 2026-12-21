package archive

import (
	"bytes"
	"context"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestMutationsAndContext050(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "tree")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("alpha payload\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.bin"), bytes.Repeat([]byte{1, 2, 3, 4}, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Pack(&buf, []string{root}, Options{}); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := OpenReaderAtContext(ctx, bytes.NewReader(data), int64(len(data))); !errors.Is(err, context.Canceled) {
		t.Fatalf("OpenReaderAtContext canceled error = %v", err)
	}
	a, err := OpenReaderAt(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := a.WriteEntryContext(ctx, &out, "tree/a.txt"); !errors.Is(err, context.Canceled) {
		t.Fatalf("WriteEntryContext canceled error = %v", err)
	}
	rng := rand.New(rand.NewSource(20261221))
	for i := 0; i < 64; i++ {
		idx := rng.Intn(len(data))
		mut := append([]byte(nil), data...)
		mut[idx] ^= byte(1 + rng.Intn(255))
		ma, err := OpenReaderAt(bytes.NewReader(mut), int64(len(mut)))
		if err == nil {
			if verr := ma.Verify(); verr == nil {
				t.Fatalf("single-byte corruption at %d was not detected", idx)
			}
		}
	}
	for _, n := range []int{0, 1, 31, 32, len(data) / 2, len(data) - 56, len(data) - 1} {
		if n < 0 || n >= len(data) {
			continue
		}
		if _, err := OpenReaderAt(bytes.NewReader(data[:n]), int64(n)); err == nil {
			t.Fatalf("truncated archive at %d was accepted", n)
		}
	}
}
