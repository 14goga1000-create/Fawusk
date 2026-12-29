package faw5

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func uWrite(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func uRead(t *testing.T, a *Archive, name string) []byte {
	t.Helper()
	rc, err := a.Open(name)
	if err != nil {
		t.Fatalf("open %s: %v", name, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return b
}

func TestUpdateReusesChunks(t *testing.T) {
	dir := t.TempDir()
	content := func(seed byte, n int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = seed + byte(i/37)
		}
		return b
	}
	a0 := content(1, 1200)
	b0 := content(40, 900)
	aPath := uWrite(t, dir, "a.txt", a0)
	bPath := uWrite(t, dir, "b.txt", b0)
	opts := DefaultOptions()
	opts.Codec = CodecStore
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 64, 128, 256
	var first bytes.Buffer
	st, err := Pack(&first, []string{aPath, bPath}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if st.UniqueChunks < 4 {
		t.Fatalf("expected several chunks, got %d", st.UniqueChunks)
	}
	arc, err := OpenReaderAt(bytes.NewReader(first.Bytes()), int64(first.Len()), OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer arc.Close()
	cPath := uWrite(t, dir, "c.txt", content(90, 700))
	bNew := content(140, 800)
	bNewPath := uWrite(t, dir, "b2.txt", bNew)
	var out bytes.Buffer
	changes := []Change{
		{Kind: ChangeAdd, Path: "c.txt", Source: cPath},
		{Kind: ChangeReplace, Path: "b.txt", Source: bNewPath},
		{Kind: ChangeRename, Path: "a.txt", NewName: "renamed/a.txt"},
	}
	us, err := arc.Update(&out, changes, UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if us.ReusedChunks == 0 || us.NewChunks == 0 || us.RemovedChunks == 0 {
		t.Fatalf("unexpected reuse stats: %+v", us)
	}
	upd, err := OpenReaderAt(bytes.NewReader(out.Bytes()), int64(out.Len()), OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer upd.Close()
	if err := upd.Verify(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(uRead(t, upd, "renamed/a.txt"), a0) || !bytes.Equal(uRead(t, upd, "b.txt"), bNew) || !bytes.Equal(uRead(t, upd, "c.txt"), content(90, 700)) {
		t.Fatal("updated contents differ")
	}
	if _, ok := upd.Entry("a.txt"); ok {
		t.Fatal("old name still present")
	}
	var buf bytes.Buffer
	us2, err := upd.Update(&buf, []Change{{Kind: ChangeDelete, Path: "b.txt"}}, UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if us2.Files != 2 {
		t.Fatalf("files=%d", us2.Files)
	}
	fin, err := OpenReaderAt(bytes.NewReader(buf.Bytes()), int64(buf.Len()), OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer fin.Close()
	if _, ok := fin.Entry("b.txt"); ok {
		t.Fatal("deleted file still present")
	}
	if err := fin.Verify(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateFileAtomic(t *testing.T) {
	dir := t.TempDir()
	src := uWrite(t, dir, "x.txt", []byte("hello update"))
	opts := DefaultOptions()
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 64, 128, 256
	arcPath := filepath.Join(dir, "a.faw5")
	f, err := os.Create(arcPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Pack(f, []string{src}, opts); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	before, _ := os.ReadFile(arcPath)
	bad := []Change{{Kind: ChangeDelete, Path: "missing.txt"}}
	if _, err := UpdateFile(arcPath, bad, OpenOptions{}, UpdateOptions{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
	afterBad, _ := os.ReadFile(arcPath)
	if !bytes.Equal(before, afterBad) {
		t.Fatal("failed update modified archive")
	}
	y := uWrite(t, dir, "y.txt", []byte("new file"))
	us, err := UpdateFile(arcPath, []Change{{Kind: ChangeAdd, Path: "y.txt", Source: y}}, OpenOptions{}, UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if us.NewChunks == 0 {
		t.Fatal("expected new chunks")
	}
	arc, err := Open(arcPath, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer arc.Close()
	if got := string(uRead(t, arc, "y.txt")); got != "new file" {
		t.Fatalf("got %q", got)
	}
	if err := arc.Verify(); err != nil {
		t.Fatal(err)
	}
}
