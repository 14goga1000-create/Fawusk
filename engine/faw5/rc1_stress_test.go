package faw5_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"engine/v2/faw5"
)

func rcStress(t *testing.T) {
	if os.Getenv("FAW_RC_STRESS") != "1" {
		t.Skip("set FAW_RC_STRESS=1 for RC stress tests")
	}
}

func rcTree(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	if err := os.MkdirAll(filepath.Join(root, "nested", "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a.bin"), bytes.Repeat([]byte("abcdefgh"), 1<<14), 0o644); err != nil {
		t.Fatal(err)
	}
	dup := bytes.Repeat([]byte("abcdefgh"), 1<<14)
	if err := os.WriteFile(filepath.Join(root, "nested", "dup.bin"), dup, 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func rcPackFile(t *testing.T, root string, opts faw5.Options, password []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.faw5")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := faw5.Pack(f, []string{root}, opts); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRC1StressConcurrentFaw5(t *testing.T) {
	rcStress(t)
	root := rcTree(t)
	plain := rcPackFile(t, root, faw5.Options{Codec: faw5.CodecStore, RecoveryPercent: 5}, nil)
	enc := rcPackFile(t, root, faw5.Options{Codec: faw5.CodecStore, RecoveryPercent: 5, Password: []byte("rc1-password")}, nil)
	a, err := faw5.Open(enc, faw5.OpenOptions{Password: []byte("rc1-password")})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 4; j++ {
				if err := a.Verify(); err != nil {
					errs <- err
					return
				}
				rc, err := a.Open("root/a.bin")
				if err != nil {
					errs <- err
					return
				}
				if _, err := io.Copy(io.Discard, rc); err != nil {
					rc.Close()
					errs <- err
					return
				}
				if err := rc.Close(); err != nil {
					errs <- err
					return
				}
				if _, err := faw5.Open(plain, faw5.OpenOptions{}); err != nil {
					errs <- err
					return
				}
				var out bytes.Buffer
				if _, err := a.Update(&out, []faw5.Change{{Kind: faw5.ChangeRename, Path: "root/a.bin", NewName: "renamed.bin"}}, faw5.UpdateOptions{}); err != nil {
					errs <- err
					return
				}
				var pbuf bytes.Buffer
				if _, err := faw5.Pack(&pbuf, []string{root}, faw5.Options{Codec: faw5.CodecStore}); err != nil {
					errs <- err
					return
				}
				vol := filepath.Join(t.TempDir(), "vol")
				if _, _, err := faw5.PackVolumes(vol, []string{root}, faw5.Options{Codec: faw5.CodecStore, VolumeSize: 1024, RecoveryPercent: 5}); err != nil {
					errs <- err
					return
				}
				va, err := faw5.Open(vol, faw5.OpenOptions{})
				if err != nil {
					errs <- err
					return
				}
				if err := va.Verify(); err != nil {
					va.Close()
					errs <- err
					return
				}
				va.Close()
				var rec bytes.Buffer
				if _, err := a.Recover(&rec); err != nil {
					errs <- err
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

func TestRC1CorruptTruncatedAndFailingWriter(t *testing.T) {
	rcStress(t)
	root := rcTree(t)
	good := rcPackFile(t, root, faw5.Options{Codec: faw5.CodecStore, RecoveryPercent: 5}, nil)
	data, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 1, 63, 64, len(data) / 2, len(data) - 64, len(data) - 33, len(data) - 1} {
		if n < 0 || n > len(data) {
			continue
		}
		if _, err := faw5.OpenReaderAt(bytes.NewReader(data[:n]), int64(n), faw5.OpenOptions{}); err == nil {
			t.Fatalf("truncated archive at %d opened without error", n)
		}
	}
	for _, off := range []int{0, 9, 64, len(data) / 2, len(data) - 33, len(data) - 1} {
		bad := append([]byte(nil), data...)
		bad[off] ^= 0xff
		a, err := faw5.OpenReaderAt(bytes.NewReader(bad), int64(len(bad)), faw5.OpenOptions{})
		if err == nil {
			if _, err := a.Open("root/a.bin"); err == nil {
				if _, err := io.ReadAll(mustRead(a, "root/a.bin")); err == nil {
					t.Fatalf("corrupt archive accepted at offset %d", off)
				}
			}
			if err := a.Verify(); err == nil {
				t.Fatalf("corrupt archive verified at offset %d", off)
			}
			a.Close()
		}
	}
	for _, limit := range []int{0, 1, 63, 100, len(data) - 1} {
		w := &rcFailWriter{limit: limit}
		if _, err := faw5.Pack(w, []string{root}, faw5.Options{Codec: faw5.CodecStore}); err == nil {
			t.Fatalf("Pack succeeded with failing writer limit %d", limit)
		}
	}
}

type rcFailWriter struct{ n, limit int }

func (w *rcFailWriter) Write(p []byte) (int, error) {
	if w.n >= w.limit {
		return 0, errors.New("rc1: disk full")
	}
	room := w.limit - w.n
	if len(p) > room {
		w.n = w.limit
		return room, errors.New("rc1: disk full")
	}
	w.n += len(p)
	return len(p), nil
}

type rcReadCloser struct{ io.Reader }

func (rcReadCloser) Close() error { return nil }

func mustRead(a *faw5.Archive, name string) io.ReadCloser {
	rc, err := a.Open(name)
	if err != nil {
		return io.NopCloser(bytes.NewReader(nil))
	}
	return rc
}

func TestRC1UpdateFileFailureCleanup(t *testing.T) {
	rcStress(t)
	root := rcTree(t)
	arch := rcPackFile(t, root, faw5.Options{Codec: faw5.CodecStore, RecoveryPercent: 5}, nil)
	before, err := os.ReadFile(arch)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(arch)
	_, err = faw5.UpdateFile(arch, []faw5.Change{{Kind: faw5.ChangeAdd, Path: "missing", Source: filepath.Join(dir, "does-not-exist")}}, faw5.OpenOptions{}, faw5.UpdateOptions{})
	if err == nil {
		t.Fatal("UpdateFile with missing source succeeded")
	}
	after, err := os.ReadFile(arch)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("original archive changed on failed update: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if len(e.Name()) >= 12 && e.Name()[:12] == ".faw5-update" {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
	_ = time.Now
}
