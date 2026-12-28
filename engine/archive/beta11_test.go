package archive

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	faweng "engine/v2/internal/faweng"
)

func beta11PackOne(t *testing.T, data []byte, opts Options) []byte {
	t.Helper()
	p := filepath.Join(t.TempDir(), "a.bin")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := Pack(&buf, []string{p}, opts); err != nil {
		t.Fatal(err)
	}
	return append([]byte(nil), buf.Bytes()...)
}

type beta11CutWriter struct {
	limit int
	n     int
}

func (w *beta11CutWriter) Write(p []byte) (int, error) {
	rem := w.limit - w.n
	if rem <= 0 {
		return 0, nil
	}
	if rem >= len(p) {
		w.n += len(p)
		return len(p), nil
	}
	w.n += rem
	return rem, nil
}

type beta11HalfWriter struct{}

func (beta11HalfWriter) Write(p []byte) (int, error) { return len(p) / 2, nil }

type beta11CancelWriter struct {
	cancel context.CancelFunc
	calls  int
}

func (w *beta11CancelWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == 1 {
		w.cancel()
	}
	return len(p), nil
}

type beta11ErrWriter struct{ err error }

func (w beta11ErrWriter) Write(p []byte) (int, error) { return 0, w.err }

type beta11EOFReaderAt struct {
	b []byte
}

func (r beta11EOFReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= int64(len(r.b)) {
		return 0, io.EOF
	}
	n := copy(p, r.b[off:])
	if int64(off)+int64(n) == int64(len(r.b)) {
		return n, io.EOF
	}
	return n, nil
}

func TestBeta11ArchiveReaderAtEOFWithFullRead(t *testing.T) {
	opts := Options{Engine: faweng.Options{BlockSize: 1024, Workers: 1}}
	arch := beta11PackOne(t, bytes.Repeat([]byte("eof-full-"), 100), opts)
	if _, err := OpenReaderAt(beta11EOFReaderAt{b: arch}, int64(len(arch))); err != nil {
		t.Fatalf("OpenReaderAt EOF+full read: %v", err)
	}
}

func TestBeta11ArchivePackShortWrite(t *testing.T) {
	opts := Options{Engine: faweng.Options{BlockSize: 1024, Workers: 1}}
	arch := beta11PackOne(t, bytes.Repeat([]byte("pack-short-"), 300), opts)
	// Pack a real file through a writer that accepts everything except the
	// final footer byte.
	p := filepath.Join(t.TempDir(), "a.bin")
	if err := os.WriteFile(p, bytes.Repeat([]byte("pack-short-"), 300), 0o644); err != nil {
		t.Fatal(err)
	}
	w := &beta11CutWriter{limit: len(arch) - 1}
	err := Pack(w, []string{p}, opts)
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("Pack short write err = %v, want io.ErrShortWrite", err)
	}
}

func TestBeta11ArchiveWriteEntryErrors(t *testing.T) {
	opts := Options{Engine: faweng.Options{BlockSize: 1024, Workers: 1}}
	arch := beta11PackOne(t, bytes.Repeat([]byte("entry-error-"), 600), opts)
	a, err := OpenReaderAt(bytes.NewReader(arch), int64(len(arch)))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.WriteEntry(beta11HalfWriter{}, "a.bin"); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("WriteEntry short write err = %v, want io.ErrShortWrite", err)
	}
	boom := errors.New("disk boom")
	if err := a.WriteEntry(beta11ErrWriter{err: boom}, "a.bin"); !errors.Is(err, boom) {
		t.Fatalf("WriteEntry writer error = %v, want boom", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cw := &beta11CancelWriter{cancel: cancel}
	if err := a.WriteEntryContext(ctx, cw, "a.bin"); !errors.Is(err, context.Canceled) {
		t.Fatalf("WriteEntryContext mid-write cancel err = %v, want context.Canceled", err)
	}
}
