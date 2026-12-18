package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPackSelection081(t *testing.T) {
	entries := []archiveEntry{{Name: "parent/a"}, {Name: "parent/b", Directory: true}}
	for _, c := range []struct {
		selection []int
		want      []string
	}{
		{nil, []string{"parent"}}, {[]int{1}, []string{"parent/b"}}, {[]int{0, 1}, []string{"parent/a", "parent/b"}}, {[]int{-1, 1, 1, 99}, []string{"parent/b"}},
	} {
		if got := packInputs("parent", "dir", entries, c.selection); !reflect.DeepEqual(got, c.want) {
			t.Fatal(got, c.want)
		}
	}
	if got := packInputs("file.txt", "file", entries, []int{1}); !reflect.DeepEqual(got, []string{"file.txt"}) {
		t.Fatal(got)
	}
	if got := packInputs("archive.faw", "archive", entries, nil); got != nil {
		t.Fatal(got)
	}
}
func TestPackSkipScan081(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(root, "selected.folder")
	os.Mkdir(src, 0700)
	// Safe, non-executable fixture matching the existing EICAR test signature.
	data := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	if err := os.WriteFile(filepath.Join(src, "test.txt"), data, 0600); err != nil {
		t.Fatal(err)
	}
	unrelated := filepath.Join(root, "unrelated.txt")
	os.WriteFile(unrelated, []byte("not selected"), 0600)
	if name := packOutputName([]string{src}, root, "faw"); name != filepath.Join(root, "selected.folder.faw") {
		t.Fatal(name)
	}
	for _, format := range []string{"faw1", "faw2", "faw3", "zip"} {
		ext := "faw"
		if format == "zip" {
			ext = "zip"
		}
		out := filepath.Join(root, format+"."+ext)
		r, e := packWithScanChoice(context.Background(), []string{src}, out, format, 1, false, nil)
		if e != nil || r != nil {
			t.Fatal(format, r, e)
		}
		scan := scanSecurity(context.Background(), out, nil)
		if !scan.blocked() || scan.TestSignal == 0 {
			t.Fatal("skip must not suppress later scanning", format, scan)
		}
		// Checked archive listing must contain only the selected root and its file.
		list, e := scanArchive(context.Background(), out, nil)
		if e != nil {
			t.Fatal(e)
		}
		for _, entry := range list {
			if strings.Contains(entry.Name, "unrelated") {
				t.Fatal(entry)
			}
		}
		blocked := filepath.Join(root, format+"-checked."+ext)
		r, e = packWithScanChoice(context.Background(), []string{src}, blocked, format, 1, true, nil)
		if e == nil || r == nil || !r.blocked() {
			t.Fatal("checked packing must block", format, r, e)
		}
		if _, e = os.Stat(blocked); !os.IsNotExist(e) {
			t.Fatal("blocked output published", e)
		}
	}
}
func TestPackSkipKeepsSafety081(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	source := filepath.Join(root, "good.txt")
	os.WriteFile(source, []byte("original"), 0600)
	_, e = packWithScanChoice(context.Background(), []string{source}, source, "faw3", 1, false, nil)
	if e == nil {
		t.Fatal("source overwrite allowed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := filepath.Join(root, "cancelled.faw")
	_, e = packWithScanChoice(ctx, []string{source}, out, "faw3", 1, false, nil)
	if e == nil {
		t.Fatal("cancel ignored")
	}
	if _, e = os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("cancel output published")
	}
	bad := filepath.Join(root, "CON.txt")
	os.WriteFile(bad, []byte("x"), 0600)
	_, e = packWithScanChoice(context.Background(), []string{bad}, filepath.Join(root, "bad.faw"), "faw3", 1, false, nil)
	if e == nil {
		t.Fatal("unsafe path accepted")
	}
}
