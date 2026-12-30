package zipfast

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestZipfastModesAndFast(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "m.zip")
	w, err := CreateFast(path)
	if err != nil {
		t.Fatal(err)
	}
	mod := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	if err := w.Add("plain.txt", []byte("abc"), MethodDeflate, mod); err != nil {
		t.Fatal(err)
	}
	if err := w.AddMode("run.sh", []byte("echo hi"), MethodDeflate, mod, 0o755|os.ModeSetuid); err != nil {
		t.Fatal(err)
	}
	if err := w.AddMode("link", []byte("../target"), MethodStore, mod, os.ModeSymlink|0o777); err != nil {
		t.Fatal(err)
	}
	if err := w.AddMode("dir/", nil, MethodStore, mod, os.ModeDir|0o750); err != nil {
		t.Fatal(err)
	}
	if err := w.Add("dev", []byte("x"), MethodStore, mod); err != nil {
		t.Fatal(err)
	}
	rc, err := w.CreateMode("fifo", MethodStore, mod, os.ModeNamedPipe|0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rc.Write([]byte("f")); err != nil {
		t.Fatal(err)
	}
	if err := rc.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	byName := map[string]Entry{}
	for _, e := range r.Entries() {
		byName[e.Name] = e
	}
	if got := byName["plain.txt"].Mode; got != 0o666 {
		t.Fatalf("default file mode = %v, want 0666", got)
	}
	if got := byName["run.sh"].Mode; got&0o777 != 0o755 || got&os.ModeSetuid == 0 {
		t.Fatalf("run.sh mode = %v", got)
	}
	if got := byName["link"].Mode; got&os.ModeSymlink == 0 {
		t.Fatalf("link mode = %v, want symlink", got)
	}
	if got := byName["dir/"].Mode; !got.IsDir() || got.Perm() != 0o750 {
		t.Fatalf("dir mode = %v", got)
	}
	if got := byName["fifo"].Mode; got&os.ModeNamedPipe == 0 || got.Perm() != 0o600 {
		t.Fatalf("fifo mode = %v", got)
	}
	rc2, err := r.Open("run.sh")
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(rc2)
	rc2.Close()
	if err != nil || !bytes.Equal(b, []byte("echo hi")) {
		t.Fatalf("run.sh data = %q, %v", b, err)
	}
	_ = io.Discard
}
