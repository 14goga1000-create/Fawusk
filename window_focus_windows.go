package main

import "unsafe"

const (
	spiGetWorkArea = 0x0030
	swRestore      = 9
	swShow         = 5
	swpNoSize      = 0x0001
	swpNoMove      = 0x0002
	swpShowWindow  = 0x0040
)

func workAreaRect() rect {
	var wa rect
	ok, _, _ := proc(user, "SystemParametersInfoW").Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&wa)), 0)
	if ok != 0 && wa.Right > wa.Left && wa.Bottom > wa.Top {
		return wa
	}
	cw, _, _ := proc(user, "GetSystemMetrics").Call(0)
	ch, _, _ := proc(user, "GetSystemMetrics").Call(1)
	if cw == 0 || ch == 0 {
		cw, ch = 1280, 720
	}
	return rect{Right: int32(cw), Bottom: int32(ch)}
}

func centeredOnWorkArea(w, h int32) (int32, int32) {
	wa := workAreaRect()
	x := wa.Left + (wa.Right-wa.Left-w)/2
	y := wa.Top + (wa.Bottom-wa.Top-h)/2
	if x < wa.Left {
		x = wa.Left
	}
	if y < wa.Top {
		y = wa.Top
	}
	return x, y
}

func forceForegroundWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if alive, _, _ := proc(user, "IsWindow").Call(hwnd); alive == 0 {
		return
	}
	if iconic, _, _ := proc(user, "IsIconic").Call(hwnd); iconic != 0 {
		_, _, _ = proc(user, "ShowWindow").Call(hwnd, swRestore)
	} else {
		_, _, _ = proc(user, "ShowWindow").Call(hwnd, swShow)
	}
	_, _, _ = proc(user, "BringWindowToTop").Call(hwnd)
	tid, _, _ := proc(kernel, "GetCurrentThreadId").Call()
	fg, _, _ := proc(user, "GetForegroundWindow").Call()
	if fg != 0 {
		fgTid, _, _ := proc(user, "GetWindowThreadProcessId").Call(fg, 0)
		if fgTid != 0 && fgTid != tid {
			_, _, _ = proc(user, "AttachThreadInput").Call(tid, fgTid, 1)
			defer proc(user, "AttachThreadInput").Call(tid, fgTid, 0)
		}
	}
	flags := uintptr(swpNoSize | swpNoMove | swpShowWindow)
	_, _, _ = proc(user, "SetWindowPos").Call(hwnd, ^uintptr(0), 0, 0, 0, 0, flags)
	_, _, _ = proc(user, "SetWindowPos").Call(hwnd, ^uintptr(1), 0, 0, 0, 0, flags)
	_, _, _ = proc(user, "SetForegroundWindow").Call(hwnd)
	_, _, _ = proc(user, "BringWindowToTop").Call(hwnd)
	_, _, _ = proc(user, "SetFocus").Call(hwnd)
}
