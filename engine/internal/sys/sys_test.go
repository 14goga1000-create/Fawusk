package sys

import (
	"engine/v2/internal/errcore"
	"testing"
	"time"
)

func TestSysFileOperations(t *testing.T) {
	dir := t.TempDir()
	f, err := CreateTemp(dir, "demo-*.tmp")
	if err != nil {
		t.Fatal(err)
	}
	name := f.Name()
	if _, err := f.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	fi, err := Stat(name)
	if err != nil || fi.Size() != 5 {
		t.Fatalf("stat: %v %v", fi, err)
	}
	now := time.Now()
	if err := Chtimes(name, now, now); err != nil {
		t.Fatal(err)
	}
	if err := Rename(name, name+".ren"); err != nil {
		t.Fatal(err)
	}
	if _, err := Lstat(name + ".ren"); err != nil {
		t.Fatal(err)
	}
	if err := Remove(name + ".ren"); err != nil {
		t.Fatal(err)
	}
	if _, err := Stat(name + ".ren"); !errcore.Is(err, ErrNotExist) {
		t.Fatalf("expected ErrNotExist, got %v", err)
	}
	nested := dir + "/nested"
	if err := MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	ents, err := ReadDir(dir)
	if err != nil || len(ents) == 0 {
		t.Fatalf("ReadDir: %v %v", ents, err)
	}
	if err := Remove(nested); err != nil {
		t.Fatal(err)
	}
	_ = ModePerm
}
