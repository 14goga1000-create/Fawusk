package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func TestV16ReadDirBounded(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 6; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%d.txt", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list, err := readDirBounded(dir, 6)
	if err != nil || len(list) != 6 {
		t.Fatalf("limit=6 list=%d err=%v", len(list), err)
	}
	_, err = readDirBounded(dir, 5)
	if err == nil || !strings.Contains(err.Error(), "5") {
		t.Fatalf("limit=5 err=%v", err)
	}
	if _, err := readDirBounded(filepath.Join(dir, "missing"), 5); err == nil {
		t.Fatal("missing dir must error")
	}
}

func TestV16SafeNameLongPaths(t *testing.T) {
	if _, err := safeName("root/folder/file.txt"); err != nil {
		t.Fatalf("valid name rejected: %v", err)
	}
	long := "root/" + strings.Repeat("a", 3000)
	if _, err := safeName(long); err == nil || !strings.Contains(err.Error(), "длин") {
		t.Fatalf("too long archive path err=%v", err)
	}
	for _, bad := range []string{"/abs", "C:/evil", "root/../x"} {
		if _, err := safeName(bad); err == nil {
			t.Fatalf("unsafe path %q accepted", bad)
		}
	}
}

func TestV16PlanMissingAndFileInput(t *testing.T) {
	base := t.TempDir()
	out := filepath.Join(base, "out.faw")
	missing := filepath.Join(base, "no-such-path")
	if _, _, err := plan(context.Background(), []string{missing}, out); err == nil || !strings.Contains(err.Error(), "no-such-path") {
		t.Fatalf("missing input err=%v", err)
	}
	file := filepath.Join(base, "one.txt")
	if err := os.WriteFile(file, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, total, err := plan(context.Background(), []string{file}, out)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || total != 5 || items[0].name != "one.txt" {
		t.Fatalf("file plan items=%v total=%d", items, total)
	}
	// Архив рядом с исходником внутри входной папки запрещён без паники/зависания.
	dir := filepath.Join(base, "folder")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(dir, "inside.faw")
	if _, _, err := plan(context.Background(), []string{dir}, inside); err == nil || (!strings.Contains(err.Error(), "внутри") && !strings.Contains(err.Error(), "выбранной папки")) {
		t.Fatalf("archive inside input err=%v", err)
	}
}

func TestV16ReadFolderCancel(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 200; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%03d.txt", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := readFolder(ctx, dir, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("readFolder canceled err=%v", err)
	}
	rows, err := readFolder(context.Background(), dir, nil)
	if err != nil || len(rows) != 200 {
		t.Fatalf("readFolder rows=%d err=%v", len(rows), err)
	}
	for i := 1; i < len(rows); i++ {
		if strings.ToLower(rows[i-1].Name) > strings.ToLower(rows[i].Name) {
			t.Fatalf("rows not sorted: %q > %q", rows[i-1].Name, rows[i].Name)
		}
	}
}

func TestV16UISListingErrorsAndSort(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"b.txt", "A.txt", "c.txt"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	list, err := uiFSListing(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Entries) != 4 || !list.Entries[0].Dir {
		t.Fatalf("entries=%v", list.Entries)
	}
	if !sort.SliceIsSorted(list.Entries[1:], func(i, j int) bool {
		return strings.ToLower(list.Entries[1+i].Name) <= strings.ToLower(list.Entries[1+j].Name)
	}) {
		t.Fatalf("entries not sorted: %v", list.Entries)
	}
	if _, err := uiFSListing(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing listing must error")
	}
	file := filepath.Join(dir, "b.txt")
	if _, err := uiFSListing(file); err == nil {
		t.Fatal("file listing must error")
	}
}

func TestV16LongDiskPaths(t *testing.T) {
	base := t.TempDir()
	deep := base
	for i := 0; i < 8; i++ {
		deep = filepath.Join(deep, fmt.Sprintf("long_directory_component_%02d", i))
	}
	if len(deep) < 260 {
		t.Fatalf("test path too short: %d", len(deep))
	}
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Skipf("long paths unavailable: %v", err)
	}
	defer os.RemoveAll(base)
	if err := os.WriteFile(filepath.Join(deep, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Skipf("long file unavailable: %v", err)
	}
	out := filepath.Join(base, "out.faw")
	items, _, err := plan(context.Background(), []string{deep}, out)
	if err != nil {
		if !strings.Contains(err.Error(), "длин") {
			t.Fatalf("long disk path unexpected error: %v", err)
		}
		return
	}
	if len(items) < 2 {
		t.Fatalf("long disk path items=%d", len(items))
	}
	if _, err := uiFSListing(deep); err != nil && !strings.Contains(err.Error(), "длин") {
		t.Fatalf("uiFSListing long path err=%v", err)
	}
}

func TestV16ArchivePathTooLong(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Log("nested >3000-byte disk path check runs on Linux")
		return
	}
	base := t.TempDir()
	part := strings.Repeat("segment_", 6)
	deep := base
	for i := 0; i < 80; i++ {
		deep = filepath.Join(deep, fmt.Sprintf("%s_%02d", part, i))
	}
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Skipf("cannot create deep path: %v", err)
	}
	if err := os.WriteFile(filepath.Join(deep, "f.txt"), []byte("x"), 0o644); err != nil {
		t.Skipf("cannot create deep file: %v", err)
	}
	out := filepath.Join(base, "out.faw")
	_, _, err := plan(context.Background(), []string{base}, out)
	if err == nil || !strings.Contains(err.Error(), "длин") {
		t.Fatalf("expected clear too-long archive path error, got %v", err)
	}
}
