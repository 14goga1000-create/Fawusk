package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsSelectedFolder081(t *testing.T) {
	exe := os.Getenv("FAWUSK_GUI_EXE")
	if exe == "" {
		t.Skip("GUI opt-in")
	}
	root := t.TempDir()
	src := filepath.Join(root, "parent")
	selected := filepath.Join(src, "picked.folder")
	os.MkdirAll(selected, 0700)
	os.WriteFile(filepath.Join(selected, "inside.txt"), []byte("selected"), 0600)
	os.WriteFile(filepath.Join(src, "unrelated.txt"), []byte("excluded"), 0600)
	cmd := exec.Command(exe, src)
	cmd.Env = append(os.Environ(), "FAWUSK_CONFIG_DIR="+filepath.Join(root, "config"))
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer cmd.Wait()
	defer cmd.Process.Kill()
	h := waitWindow(t, "Fawusk "+appVersion, cmd.Process.Pid)
	var list uintptr
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		list, _, _ = proc(user, "GetDlgItem").Call(h, idFiles)
		n, _, _ := send.Call(list, 0x1004, 0, 0)
		if n == 2 {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	n, _, _ := send.Call(list, 0x1004, 0, 0)
	if n != 2 {
		t.Fatal("rows", n)
	}
	// Exercise the mouse event path too, not just programmatic selection.
	send.Call(list, 0x201, 1, 60|(38<<16))
	send.Call(list, 0x202, 0, 60|(38<<16))
	clicked, _, _ := send.Call(list, 0x1032, 0, 0)
	if clicked != 1 {
		t.Fatal("mouse selection", clicked)
	}
	// LVM_SETITEMSTATE is WM_USER+, so its structure must live in the GUI process.
	handle, _, e := kernel.NewProc("OpenProcess").Call(0x38, 0, uintptr(cmd.Process.Pid))
	if handle == 0 {
		t.Fatal(e)
	}
	defer kernel.NewProc("CloseHandle").Call(handle)
	remote, _, e := kernel.NewProc("VirtualAllocEx").Call(handle, 0, unsafe.Sizeof(lvItem{}), 0x3000, 4)
	if remote == 0 {
		t.Fatal(e)
	}
	defer kernel.NewProc("VirtualFreeEx").Call(handle, remote, 0, 0x8000)
	set := func(i, state uintptr) {
		v := lvItem{State: uint32(state), StateMask: 3}
		ok, _, e := kernel.NewProc("WriteProcessMemory").Call(handle, remote, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v), 0)
		if ok == 0 {
			t.Fatal(e)
		}
		send.Call(list, 0x102b, i, remote)
	}
	set(0, 3)
	set(1, 2)
	count, _, _ := send.Call(list, 0x1032, 0, 0)
	if count != 2 {
		t.Fatal("multi-selection", count)
	}
	set(1, 0)
	set(0, 3)
	post.Call(h, 0x111, idPack, 0)
	dialog := waitWindow(t, "Создать архив", cmd.Process.Pid)
	var edit uintptr
	cb := syscall.NewCallback(func(w, l uintptr) uintptr {
		var cls [64]uint16
		proc(user, "GetClassNameW").Call(w, uintptr(unsafe.Pointer(&cls[0])), 64)
		if syscall.UTF16ToString(cls[:]) == "Edit" && remoteText(w) == "picked.folder.faw" {
			edit = w
		}
		return 1
	})
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && edit == 0 {
		proc(user, "EnumChildWindows").Call(dialog, cb, 0)
		time.Sleep(40 * time.Millisecond)
	}
	if edit == 0 {
		t.Fatal("default output is not selected folder")
	}
	output := filepath.Join(root, "selected.faw")
	setText.Call(edit, ptr(u(output)))
	post.Call(dialog, 0x111, 1, 0)
	review := waitWindow(t, tr("Упаковка — Fawusk"), cmd.Process.Pid)
	skip, _, _ := proc(user, "GetDlgItem").Call(review, packReviewSkip)
	checked, _, _ := send.Call(skip, 0xf0, 0, 0)
	if checked != 0 {
		t.Fatal("skip must default to unchecked")
	}
	post.Call(review, 0x111, packReviewSave, 0)
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if _, e := os.Stat(output); e == nil {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	entries, e := scanArchive(context.Background(), output, nil)
	if e != nil {
		t.Fatal(e)
	}
	if len(entries) != 2 || entries[0].Name != "picked.folder/" && entries[0].Name != "picked.folder" {
		t.Fatal(entries)
	}
	for _, a := range entries {
		if a.Name == "parent/unrelated.txt" || a.Name == "unrelated.txt" {
			t.Fatal("unselected file packed")
		}
	}
	post.Call(h, 0x10, 0, 0)
}
