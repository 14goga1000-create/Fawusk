package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsPackReviewAndClipboard09(t *testing.T) {
	exe := os.Getenv("FAWUSK_GUI_EXE")
	if exe == "" {
		t.Skip("GUI opt-in")
	}
	root := t.TempDir()
	src := filepath.Join(root, "selected")
	os.Mkdir(src, 0700)
	os.WriteFile(filepath.Join(src, "a.txt"), []byte("safe"), 0600)
	cmd := exec.Command(exe, src)
	cmd.Env = append(os.Environ(), "FAWUSK_CONFIG_DIR="+filepath.Join(root, "prefs"))
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer cmd.Wait()
	defer cmd.Process.Kill()
	main := waitWindow(t, "Fawusk "+appVersion, cmd.Process.Pid)
	item := func(h uintptr, id int) uintptr { r, _, _ := proc(user, "GetDlgItem").Call(h, uintptr(id)); return r }
	list := uintptr(0)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		list = item(main, idFiles)
		n, _, _ := send.Call(list, 0x1004, 0, 0)
		if n == 1 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	send.Call(list, 0x201, 1, 60|(38<<16))
	send.Call(list, 0x202, 0, 60|(38<<16))
	post.Call(main, 0x111, ctxCopy, 0)
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && remoteText(item(main, idStatus)) != tr("Имена скопированы") {
		time.Sleep(30 * time.Millisecond)
	}
	if remoteText(item(main, idStatus)) != tr("Имена скопированы") {
		t.Fatal("clipboard action")
	}
	post.Call(main, 0x111, ctxProperties, 0)
	props := waitWindow(t, tr("Свойства"), cmd.Process.Pid)
	post.Call(props, 0x111, 1, 0)
	post.Call(main, 0x111, ctxPack, 0)
	save := waitWindow(t, tr("Создать архив"), cmd.Process.Pid)
	var edit uintptr
	cb := syscall.NewCallback(func(h, l uintptr) uintptr {
		var cls [64]uint16
		proc(user, "GetClassNameW").Call(h, uintptr(unsafe.Pointer(&cls[0])), 64)
		if syscall.UTF16ToString(cls[:]) == "Edit" && strings.Contains(remoteText(h), "a.faw") {
			edit = h
		}
		return 1
	})
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && edit == 0 {
		proc(user, "EnumChildWindows").Call(save, cb, 0)
		time.Sleep(30 * time.Millisecond)
	}
	if edit == 0 {
		t.Fatal("save field")
	}
	out := filepath.Join(root, "skip.faw")
	setText.Call(edit, ptr(u(out)))
	post.Call(save, 0x111, 1, 0)
	review := waitWindow(t, tr("Упаковка — Fawusk"), cmd.Process.Pid)
	body := remoteText(item(review, packReviewText))
	if !strings.Contains(body, "Файлы: 1") || !strings.Contains(body, "a.txt") || !strings.Contains(body, out) {
		t.Fatal("summary", body)
	}
	skip := item(review, packReviewSkip)
	state, _, _ := send.Call(skip, 0xf0, 0, 0)
	if state != 0 {
		t.Fatal("skip defaults on")
	}
	send.Call(skip, 0xf1, 1, 0)
	post.Call(review, 0x111, packReviewSave, 0)
	warning := waitWindow(t, "CustomAV", cmd.Process.Pid)
	post.Call(warning, 0x111, 7, 0)
	time.Sleep(100 * time.Millisecond)
	if _, e := os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("default-No risk rejection published output")
	}
	post.Call(review, 0x111, packReviewSave, 0)
	warning = waitWindow(t, "CustomAV", cmd.Process.Pid)
	post.Call(warning, 0x111, 6, 0)
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, e := os.Stat(out); e == nil {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if _, e := os.Stat(out); e != nil {
		t.Fatal("skip output", e)
	}
	post.Call(main, 0x10, 0, 0)
}

func TestWindowsContextSelectiveExtract09(t *testing.T) {
	exe := os.Getenv("FAWUSK_GUI_EXE")
	if exe == "" {
		t.Skip("GUI opt-in")
	}
	root := t.TempDir()
	src := filepath.Join(root, "source")
	os.MkdirAll(filepath.Join(src, "picked"), 0700)
	os.WriteFile(filepath.Join(src, "picked", "keep.txt"), []byte("kept"), 0600)
	os.WriteFile(filepath.Join(src, "omit.txt"), []byte("omitted"), 0600)
	archive := filepath.Join(root, "input.faw")
	if e := pack(context.Background(), []string{src}, archive, "faw3", 1, nil); e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(exe, archive)
	cmd.Env = append(os.Environ(), "FAWUSK_CONFIG_DIR="+filepath.Join(root, "prefs"))
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer cmd.Wait()
	defer cmd.Process.Kill()
	main := waitWindow(t, "Fawusk "+appVersion, cmd.Process.Pid)
	item := func(id int) uintptr { r, _, _ := proc(user, "GetDlgItem").Call(main, uintptr(id)); return r }
	deadline := time.Now().Add(8 * time.Second)
	var list uintptr
	for time.Now().Before(deadline) {
		list = item(idFiles)
		n, _, _ := send.Call(list, 0x1004, 0, 0)
		ready, _, _ := proc(user, "IsWindowEnabled").Call(item(idUnpack))
		if n == 1 && ready != 0 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	send.Call(list, 0x201, 1, 60|(38<<16))
	send.Call(list, 0x202, 0, 60|(38<<16))
	post.Call(main, 0x111, idFiles|(2<<16), list)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		n, _, _ := send.Call(list, 0x1004, 0, 0)
		if n == 2 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	n, _, _ := send.Call(list, 0x1004, 0, 0)
	if n != 2 {
		t.Fatal("archive folder navigation", n)
	}
	send.Call(list, 0x201, 1, 60|(38<<16))
	send.Call(list, 0x202, 0, 60|(38<<16))
	post.Call(main, 0x111, ctxExtract, 0)
	dialog := waitWindow(t, tr("Где создать новую папку с результатом распаковки?"), cmd.Process.Pid)
	time.Sleep(180 * time.Millisecond)
	var folderEdit uintptr
	enum := syscall.NewCallback(func(h, l uintptr) uintptr {
		var cls [64]uint16
		proc(user, "GetClassNameW").Call(h, uintptr(unsafe.Pointer(&cls[0])), 64)
		visible, _, _ := proc(user, "IsWindowVisible").Call(h)
		editable, _, _ := proc(user, "IsWindowEnabled").Call(h)
		if syscall.UTF16ToString(cls[:]) == "Edit" && visible != 0 && editable != 0 {
			folderEdit = h
		}
		return 1
	})
	proc(user, "EnumChildWindows").Call(dialog, enum, 0)
	if folderEdit != 0 {
		setText.Call(folderEdit, ptr(u(root)))
	}
	post.Call(dialog, 0x111, 1, 0)
	dest := filepath.Join(root, "input-unpacked")
	deadline = time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if _, e := os.Stat(dest); e == nil {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	b, e := os.ReadFile(filepath.Join(dest, "source", "picked", "keep.txt"))
	if e != nil || string(b) != "kept" {
		t.Fatal("selective GUI result", e, "status", remoteText(item(idStatus)), "folder edit", folderEdit, "dialog text", remoteText(dialog))
	}
	if _, e = os.Stat(filepath.Join(dest, "source", "omit.txt")); !os.IsNotExist(e) {
		t.Fatal("unselected GUI output")
	}
	post.Call(main, 0x10, 0, 0)
}
