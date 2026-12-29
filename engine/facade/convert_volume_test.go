package facade

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"engine/v2/faw5"
)

func TestConvertToFaw5Volumes(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.zip")
	convertTestZipFile(t, src)
	out := filepath.Join(dir, "out.faw.001")
	st, err := Convert(context.Background(), src, out, ConvertOptions{Overwrite: true, Faw5: faw5.Options{
		ChunkMin: 512, ChunkAvg: 1024, ChunkMax: 2048, Codec: faw5.CodecStore,
		VolumeSize: 1024, RecoveryPercent: 3,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if st.TargetFormat != "faw5" || len(st.OutputPaths) < 2 {
		t.Fatalf("expected multiple volumes, stats=%+v", st)
	}
	if _, err := os.Stat(filepath.Join(dir, "out.faw")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("base path should not be written as a single file: %v", err)
	}
	a, err := faw5.Open(out, faw5.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Verify(); err != nil {
		a.Close()
		t.Fatal(err)
	}
	if !a.HasRecovery() {
		a.Close()
		t.Fatal("recovery records lost in converted archive")
	}
	rc, err := a.Open("top/hello.txt")
	if err != nil {
		a.Close()
		t.Fatal(err)
	}
	got, err := io.ReadAll(rc)
	rc.Close()
	a.Close()
	if err != nil || string(got) != "hello faw5 beta4\n" {
		t.Fatalf("content mismatch: %v %q", err, got)
	}
	if _, err := Convert(context.Background(), out, filepath.Join(dir, "back.zip"), ConvertOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := Convert(context.Background(), src, out, ConvertOptions{Faw5: faw5.Options{VolumeSize: 1024}}); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("expected ErrExist without overwrite, got %v", err)
	}
	if st2, err := Convert(context.Background(), src, out, ConvertOptions{Overwrite: true, Faw5: faw5.Options{VolumeSize: 1024}}); err != nil {
		t.Fatal(err)
	} else if len(st2.OutputPaths) == 0 {
		t.Fatalf("overwrite output %+v", st2)
	} else if n := faw5.VolumeCount(filepath.Join(dir, "out.faw")); n != len(st2.OutputPaths) {
		t.Fatalf("stale volume parts after overwrite: count=%d paths=%v", n, st2.OutputPaths)
	}
	baseIn := filepath.Join(dir, "out.faw")
	if _, err := Convert(context.Background(), baseIn, filepath.Join(dir, "base.zip"), ConvertOptions{}); err != nil {
		t.Fatalf("convert from volume base path: %v", err)
	}
	if _, err := Convert(context.Background(), src, filepath.Join(dir, "bad.faw.001"), ConvertOptions{Faw5: faw5.Options{VolumeSize: 100}}); err == nil {
		t.Fatal("expected invalid volume size error")
	}
	if n := faw5.VolumeCount(filepath.Join(dir, "bad.faw")); n != 0 {
		t.Fatalf("leftover parts after failed volume convert: %d", n)
	}
}
