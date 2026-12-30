package main

import (
	"os"
	"syscall"
)

// Windows GUI-subsystem binaries have no console attached. For CLI commands
// attach to the launching console, or open a new console when there is none
// and stdio is not redirected. Redirection to files/pipes is left untouched.
const (
	dWAttachParentProcess = uintptr(0xFFFFFFFF)
	dWStdInputHandle      = uintptr(0xFFFFFFF6)
	dWStdOutputHandle     = uintptr(0xFFFFFFF5)
	dWStdErrorHandle      = uintptr(0xFFFFFFF4)
)

func cliPrepareConsole() {
	kernel := syscall.NewLazyDLL("kernel32.dll")
	attachConsole := kernel.NewProc("AttachConsole")
	allocConsole := kernel.NewProc("AllocConsole")
	getStdHandle := kernel.NewProc("GetStdHandle")
	getFileType := kernel.NewProc("GetFileType")

	usable := func(which uintptr) bool {
		h, _, _ := getStdHandle.Call(which)
		if h == 0 || h == ^uintptr(0) {
			return false
		}
		t, _, _ := getFileType.Call(h)
		return t != 0 // FILE_TYPE_UNKNOWN means the handle is not usable
	}

	if attached, _, _ := attachConsole.Call(dWAttachParentProcess); attached == 0 {
		// No parent console. Allocate one only if stdio is not redirected.
		if !usable(dWStdOutputHandle) && !usable(dWStdErrorHandle) {
			if ok, _, _ := allocConsole.Call(); ok == 0 {
				return
			}
		}
	}
	reopen := func(which uintptr, dst **os.File, path string, flag int) {
		if usable(which) {
			return
		}
		if f, e := os.OpenFile(path, flag, 0); e == nil {
			*dst = f
		}
	}
	reopen(dWStdOutputHandle, &os.Stdout, "CONOUT$", os.O_WRONLY)
	reopen(dWStdErrorHandle, &os.Stderr, "CONOUT$", os.O_WRONLY)
	reopen(dWStdInputHandle, &os.Stdin, "CONIN$", os.O_RDONLY)
}
