package main

import (
	"syscall"
	"unsafe"
)

const (
	wsnIDText = 5601
	wsnIDOK   = 5602
)

var (
	wsnRegistered bool
	wsnHwnd       uintptr
)

func wsnControl(id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0, ptr(u(class)), ptr(u(caption)), 0x50000000|style, uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)), wsnHwnd, uintptr(id), 0, 0)
	if r != 0 {
		send.Call(r, 0x30, font, 1)
	}
	return r
}

func wsnText(h uintptr) string {
	n, _, _ := proc(user, "GetWindowTextLengthW").Call(h)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+2)
	proc(user, "GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func wsnProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 1:
		wsnHwnd = h
		wsnControl(wsnIDText, "EDIT", "", 0x00800004|0x00000800|0x00000040|0x00200000, 20, 18, 600, 372)
		wsnControl(wsnIDOK, "BUTTON", tr("Закрыть"), 0x00000001, 260, 406, 120, 32)
		proc(user, "SetFocus").Call(wsnHwnd)
		return 0
	case 0x111:
		switch int(w & 0xffff) {
		case wsnIDOK, 2, 1:
			proc(user, "DestroyWindow").Call(h)
		}
		return 0
	case 0x10:
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 2:
		wsnHwnd = 0
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

func showWhatsNewIfNeeded() {
	if !shouldShowWhatsNew() || mainWindow == 0 || busy || modalWindowOpen() {
		return
	}
	title, body := whatsNewNotes(appVersion, currentSettings().Language)
	if !wsnRegistered {
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), WndProc: syscall.NewCallback(wsnProc), Instance: instance, Background: bg, Class: u("FawuskWhatsNewWindow")}
		if r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl))); r == 0 {
			return
		}
		wsnRegistered = true
	}
	var pr rect
	proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&pr)))
	w, h := scaled(640), scaled(480)
	x := pr.Left + (pr.Right-pr.Left-w)/2
	y := pr.Top + (pr.Bottom-pr.Top-h)/2
	if x < int32(scaled(12)) {
		x = int32(scaled(12))
	}
	if y < int32(scaled(12)) {
		y = int32(scaled(12))
	}
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskWhatsNewWindow")), ptr(u(title)), 0x00C80000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	_ = markWhatsNewSeen()
	applyWindowChrome(hwnd)
	defer resumePendingUpdates()
	ed, _, _ := proc(user, "GetDlgItem").Call(hwnd, wsnIDText)
	if ed == 0 {
		ed, _, _ = proc(user, "GetDlgItem").Call(hwnd, uintptr(wsnIDText))
	}
	if ed != 0 {
		setText.Call(ed, ptr(u(body)))
	}
	enable.Call(mainWindow, 0)
	proc(user, "ShowWindow").Call(hwnd, 5)
	forceForegroundWindow(hwnd)
	var msg msg
	for hwnd != 0 {
		if isWin, _, _ := proc(user, "IsWindow").Call(hwnd); isWin == 0 {
			break
		}
		r, _, _ := proc(user, "GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			finishModalLoop(int32(r), msg.Wparam, hwnd)
			break
		}
		if handled, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&msg))); handled != 0 {
			continue
		}
		proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&msg)))
		proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
		if isWin, _, _ := proc(user, "IsWindow").Call(hwnd); isWin == 0 {
			break
		}
	}
	enable.Call(mainWindow, 1)
	if isIconic, _, _ := proc(user, "IsIconic").Call(mainWindow); isIconic == 0 {
		forceForegroundWindow(mainWindow)
	}
}
