package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestSelectiveExtraction09(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	src := filepath.Join(root, "source")
	os.MkdirAll(filepath.Join(src, "folder", "empty"), 0700)
	os.WriteFile(filepath.Join(src, "folder", "keep.txt"), []byte("keep"), 0600)
	os.WriteFile(filepath.Join(src, "other.txt"), []byte("omit"), 0600)
	for _, format := range []string{"faw1", "faw2", "faw3", "zip"} {
		ext := "faw"
		if format == "zip" {
			ext = "zip"
		}
		archive := filepath.Join(root, format+"."+ext)
		if e := pack(context.Background(), []string{src}, archive, format, 1, nil); e != nil {
			t.Fatal(e)
		}
		dest := filepath.Join(root, format+"-selected")
		r, e := secureUnpackSelected(context.Background(), archive, dest, []extractionChoice{{"source/folder", true}}, nil, nil)
		if e != nil || !r.permitted() {
			t.Fatal(format, r.summary(), e)
		}
		got, e := os.ReadFile(filepath.Join(dest, "source", "folder", "keep.txt"))
		if e != nil || string(got) != "keep" {
			t.Fatal(e)
		}
		if _, e = os.Stat(filepath.Join(dest, "source", "other.txt")); !os.IsNotExist(e) {
			t.Fatal("unselected file published")
		}
		if st, e := os.Stat(filepath.Join(dest, "source", "folder", "empty")); e != nil || !st.IsDir() {
			t.Fatal("empty folder", e)
		}
		if len(r.Files) != 2 {
			t.Fatal("all entries must still be scanned", r.Files)
		}
		dest = filepath.Join(root, format+"-missing")
		_, e = secureUnpackSelected(context.Background(), archive, dest, []extractionChoice{{"missing.txt", false}}, nil, nil)
		if e == nil {
			t.Fatal("missing selection accepted")
		}
		if _, e = os.Stat(dest); !os.IsNotExist(e) {
			t.Fatal("missing selection published")
		}
	}
}
func TestSelectiveExtractionUnselectedThreat09(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	src := filepath.Join(root, "source")
	os.Mkdir(src, 0700)
	os.WriteFile(filepath.Join(src, "keep.txt"), []byte("clean"), 0600)
	os.WriteFile(filepath.Join(src, "test.txt"), []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*"), 0600)
	archive := filepath.Join(root, "test.faw")
	if e := pack(context.Background(), []string{src}, archive, "faw3", 1, nil); e != nil {
		t.Fatal(e)
	}
	dest := filepath.Join(root, "blocked")
	choices := []extractionChoice{{"source/keep.txt", false}}
	r, e := secureUnpackSelected(context.Background(), archive, dest, choices, nil, nil)
	if e == nil || r.TestSignal == 0 {
		t.Fatal("unselected detection bypassed", r, e)
	}
	if _, e = os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("blocked output published")
	}
	approved := scanSecurity(context.Background(), archive, nil)
	consent := riskConsent(approved)
	dest = filepath.Join(root, "explicit-risk")
	r, e = secureUnpackSelected(context.Background(), archive, dest, choices, &consent, nil)
	if e != nil || r.TestSignal == 0 {
		t.Fatal("consent", r, e)
	}
	if _, e = os.Stat(filepath.Join(dest, "source", "test.txt")); !os.IsNotExist(e) {
		t.Fatal("unselected test published")
	}
	for _, invalid := range []string{"../bad", "/absolute", "C:/bad", "CON"} {
		if _, e := checkedExtractionChoices([]extractionChoice{{invalid, false}}); e == nil {
			t.Fatal(invalid)
		}
	}
}
func TestSelectionDoesNotLeakIntoNestedReader09(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(root, "inner.txt")
	os.WriteFile(file, []byte("nested"), 0600)
	inner := filepath.Join(root, "inner.faw")
	pack(context.Background(), []string{file}, inner, "faw3", 1, nil)
	outer := filepath.Join(root, "outer.faw")
	pack(context.Background(), []string{inner}, outer, "faw3", 1, nil)
	r, e := secureUnpackSelected(context.Background(), outer, filepath.Join(root, "result"), []extractionChoice{{"inner.faw", false}}, nil, nil)
	if e != nil || !r.permitted() {
		t.Fatal(r.summary(), e)
	}
}
func TestPackReview09(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	folder := filepath.Join(root, "picked.folder")
	os.MkdirAll(filepath.Join(folder, "empty"), 0700)
	os.WriteFile(filepath.Join(folder, "a"), []byte("abcd"), 0600)
	r, e := preparePackReview(context.Background(), []string{folder}, filepath.Join(root, "result.faw"), "faw3", 1, true)
	if e != nil || r.Files != 1 || r.Folders != 2 || r.Bytes != 4 || !r.Selected {
		t.Fatal(r, e)
	}
	if r.summary() == "" {
		t.Fatal("empty summary")
	}
}
func TestEntryStateIndex09(t *testing.T) {
	files := []avFile{{Path: "a/b.txt", State: "clear"}, {Path: "a/nested.zip!/inner/e.txt", State: "test"}, {Path: "ab/x.txt", State: "blocked"}}
	s := buildEntryStates(files, true)
	for key, want := range map[string]string{"a": "test", "a/nested.zip": "test", "a/nested.zip!/inner": "test", "a/b.txt": "clear", "ab": "blocked"} {
		if s[key] != want {
			t.Fatal(key, s[key], want)
		}
	}
	if buildEntryStates(files, false)["a/b.txt"] != "incomplete" {
		t.Fatal("partial clear")
	}
}
func TestWorkProgress09(t *testing.T) {
	var got []workProgress
	ctx := context.WithValue(context.Background(), workProgressKey{}, workProgressObserver(func(p workProgress) { got = append(got, p) }))
	c := &copying{ctx: ctx, total: 2 << 20, label: tr("Упаковка: ") + "x", report: func(int, string) {}}
	c.Write(bytes.Repeat([]byte{0}, 1<<20))
	if len(got) != 1 || got[0].Done != 1<<20 || got[0].Phase != "pack" {
		t.Fatal(got)
	}
	now := time.Now()
	p := got[0]
	p.Started = now.Add(-5 * time.Second)
	p.Updated = now
	if s := workProgressText(p, now); s == "" {
		t.Fatal(s)
	}
	p.Total = 0
	if s := workProgressText(p, now); bytes.Contains([]byte(s), []byte(tr("осталось ~"))) {
		t.Fatal("unknown ETA", s)
	}
	choices, _ := checkedExtractionChoices([]extractionChoice{{"a", false}, {"a", false}})
	if !reflect.DeepEqual(choices, []extractionChoice{{"a", false}}) {
		t.Fatal(choices)
	}
}
func BenchmarkEntryColorLinear09(b *testing.B) {
	files := benchStateFiles09()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		name := fmt.Sprintf("dir%d", i%100)
		state := ""
		for _, f := range files {
			if len(f.Path) > len(name) && f.Path[:len(name)+1] == name+"/" && avStatePriority[f.State] > avStatePriority[state] {
				state = f.State
			}
		}
		if state == "" {
			b.Fatal("missing")
		}
	}
}
func BenchmarkEntryColorIndexed09(b *testing.B) {
	index := buildEntryStates(benchStateFiles09(), true)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		name := fmt.Sprintf("dir%d", i%100)
		if index[name] == "" {
			b.Fatal("missing")
		}
	}
}
func benchStateFiles09() []avFile {
	files := make([]avFile, 10000)
	for i := range files {
		files[i] = avFile{Path: fmt.Sprintf("dir%d/file%d.txt", i%100, i), State: "clear"}
	}
	return files
}

func BenchmarkEntryColorBuild09(b *testing.B) {
	files := benchStateFiles09()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if len(buildEntryStates(files, true)) < len(files) {
			b.Fatal("index incomplete")
		}
	}
}

func TestSelectionIndex09(t *testing.T) {
	choices := make([]extractionChoice, 2000)
	for i := range choices {
		choices[i] = extractionChoice{fmt.Sprintf("dir%d/file.txt", i), false}
	}
	choices = append(choices, extractionChoice{"folder", true})
	f := makeExtractionFilter(context.WithValue(context.Background(), extractionChoicesKey{}, choices))
	for _, a := range choices {
		if !f.matches(a.Name, true) {
			t.Fatal(a.Name)
		}
	}
	if !f.matches("folder/child/deep.txt", true) || f.matches("folder2/child.txt", false) || f.matches("dir1/file.txt/extra", false) {
		t.Fatal("selection boundaries")
	}
}

func TestSelectiveCorruptUnselectedGroup09(t *testing.T) {
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	src := filepath.Join(root, "source")
	os.Mkdir(src, 0700)
	os.WriteFile(filepath.Join(src, "a-keep.txt"), []byte("keep"), 0600)
	os.WriteFile(filepath.Join(src, "z-unselected.bin"), bytes.Repeat([]byte("0123456789"), 2*faw3Window/10+1), 0600)
	archive := filepath.Join(root, "damaged.faw")
	if e = pack(context.Background(), []string{src}, archive, "faw3", 1, nil); e != nil {
		t.Fatal(e)
	}
	cat, e := readCatalogue(context.Background(), archive)
	if e != nil || len(cat.Groups) < 2 {
		t.Fatal(e)
	}
	last := cat.Groups[len(cat.Groups)-1]
	f, e := os.OpenFile(archive, os.O_RDWR, 0600)
	if e != nil {
		t.Fatal(e)
	}
	var b [1]byte
	f.ReadAt(b[:], int64(last.Offset))
	b[0] ^= 1
	f.WriteAt(b[:], int64(last.Offset))
	f.Close()
	dest := filepath.Join(root, "result")
	r, e := secureUnpackSelected(context.Background(), archive, dest, []extractionChoice{{"source/a-keep.txt", false}}, nil, nil)
	if e == nil || r.IntegrityOK {
		t.Fatal("unselected corrupt group not rejected", r, e)
	}
	if _, e = os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("corrupt selective output published")
	}
}
