package faw5

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateEncryptedKeyedDedup(t *testing.T) {
	dir := t.TempDir()
	data := make([]byte, 700)
	for i := range data {
		data[i] = byte(i * 3)
	}
	p1 := uWrite(t, dir, "a.bin", data)
	p2 := uWrite(t, dir, "b.bin", data)
	opts := DefaultOptions()
	opts.Password = []byte("secret-pass")
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 64, 128, 256
	var first bytes.Buffer
	st, err := Pack(&first, []string{p1, p2}, opts)
	if err != nil {
		t.Fatal(err)
	}
	if st.DedupSaved == 0 {
		t.Fatal("expected encrypted dedup")
	}
	arc, err := OpenReaderAt(bytes.NewReader(first.Bytes()), int64(first.Len()), OpenOptions{Password: []byte("secret-pass")})
	if err != nil {
		t.Fatal(err)
	}
	defer arc.Close()
	if arc.h.flags&flagEncrypted == 0 || arc.h.flags&flagKeyedDedup == 0 {
		t.Fatalf("flags=%d", arc.h.flags)
	}
	raw := uRead(t, arc, "a.bin")
	if !bytes.Equal(raw, data) {
		t.Fatal("decrypted data mismatch")
	}
	if arc.chunks[0].hash == sha256.Sum256(data[:arc.chunks[0].rawLen]) {
		t.Fatal("encrypted chunk hash is plain SHA-256")
	}
	c := uWrite(t, dir, "c.bin", data)
	var out bytes.Buffer
	us, err := arc.Update(&out, []Change{
		{Kind: ChangeAdd, Path: "c.bin", Source: c},
		{Kind: ChangeRename, Path: "a.bin", NewName: "moved.bin"},
	}, UpdateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if us.NewChunks != 0 || us.ReusedChunks == 0 {
		t.Fatalf("new duplicate should reuse chunks: %+v", us)
	}
	if _, err := OpenReaderAt(bytes.NewReader(out.Bytes()), int64(out.Len()), OpenOptions{Password: []byte("wrong")}); !errors.Is(err, ErrPasswordWrong) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := OpenReaderAt(bytes.NewReader(out.Bytes()), int64(out.Len()), OpenOptions{}); !errors.Is(err, ErrPasswordRequired) {
		t.Fatalf("missing password: %v", err)
	}
	upd, err := OpenReaderAt(bytes.NewReader(out.Bytes()), int64(out.Len()), OpenOptions{Password: []byte("secret-pass")})
	if err != nil {
		t.Fatal(err)
	}
	defer upd.Close()
	if err := upd.Verify(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(uRead(t, upd, "moved.bin"), data) || !bytes.Equal(uRead(t, upd, "c.bin"), data) {
		t.Fatal("updated encrypted contents differ")
	}
	if _, ok := upd.Entry("a.bin"); ok {
		t.Fatal("old encrypted name present")
	}
	if upd.h.flags&flagEncrypted == 0 || upd.h.flags&flagKeyedDedup == 0 {
		t.Fatalf("output flags=%d", upd.h.flags)
	}
}

func TestUpdateEncryptedFileWrongPasswordPreserves(t *testing.T) {
	dir := t.TempDir()
	src := uWrite(t, dir, "a.txt", []byte("secret content"))
	opts := DefaultOptions()
	opts.Password = []byte("pass1")
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 64, 128, 256
	arcPath := filepath.Join(dir, "e.faw5")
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
	y := uWrite(t, dir, "y.txt", []byte("new secret"))
	if _, err := UpdateFile(arcPath, []Change{{Kind: ChangeAdd, Path: "y.txt", Source: y}}, OpenOptions{Password: []byte("bad")}, UpdateOptions{}); !errors.Is(err, ErrPasswordWrong) {
		t.Fatalf("expected wrong password, got %v", err)
	}
	after, _ := os.ReadFile(arcPath)
	if !bytes.Equal(before, after) {
		t.Fatal("failed encrypted update modified archive")
	}
	if _, err := UpdateFile(arcPath, []Change{{Kind: ChangeAdd, Path: "y.txt", Source: y}}, OpenOptions{Password: []byte("pass1")}, UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	arc, err := Open(arcPath, OpenOptions{Password: []byte("pass1")})
	if err != nil {
		t.Fatal(err)
	}
	defer arc.Close()
	if string(uRead(t, arc, "y.txt")) != "new secret" {
		t.Fatal("added encrypted file missing")
	}
	if err := arc.Verify(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdatePlainNotKeyed(t *testing.T) {
	dir := t.TempDir()
	src := uWrite(t, dir, "p.txt", []byte("plain data"))
	opts := DefaultOptions()
	opts.ChunkMin, opts.ChunkAvg, opts.ChunkMax = 64, 128, 256
	var out bytes.Buffer
	if _, err := Pack(&out, []string{src}, opts); err != nil {
		t.Fatal(err)
	}
	arc, err := OpenReaderAt(bytes.NewReader(out.Bytes()), int64(out.Len()), OpenOptions{Password: []byte("ignored")})
	if err != nil {
		t.Fatal(err)
	}
	defer arc.Close()
	if arc.h.flags&flagKeyedDedup != 0 || arc.h.flags&flagEncrypted != 0 {
		t.Fatalf("plain flags=%d", arc.h.flags)
	}
}
