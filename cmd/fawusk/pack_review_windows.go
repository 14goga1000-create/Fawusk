package main

import (
	"strings"
	"syscall"
	"unsafe"
)

const (
	packReviewSave   = 2201
	packReviewCancel = 2202
	packReviewSkip   = 2203
	packReviewText   = 2204
)

var packReviewWindow uintptr
var packReviewControls map[int]uintptr
var packReviewRegistered bool
var pendingPackReview *packReview
var packReviewAccepted, packReviewScan bool

func reviewControl(id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0, ptr(u(class)), ptr(u(caption)), 0x40000000|0x10000000|style, uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)), packReviewWindow, uintptr(id), instance, 0)
	packReviewControls[id] = r
	send.Call(r, 0x30, font, 1)
	return r
}
func reviewProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 1:
		packReviewWindow = h
		packReviewControls = map[int]uintptr{}
		reviewControl(packReviewText, "EDIT", strings.ReplaceAll(pendingPackReview.summary(), "\n", "\r\n"), 0x4|0x40|0x800|0x200000, 20, 20, 566, 220)
		reviewControl(packReviewSkip, "BUTTON", tr("Пропустить проверку CustomAV при создании"), 0x10000|3, 20, 252, 566, 28)
		reviewControl(0, "STATIC", tr("Флажок выключен по умолчанию. Пропуск — на свой риск, только для этой упаковки. При открытии и распаковке проверка остаётся включённой."), 0, 20, 288, 566, 62)
		reviewControl(-1, "STATIC", tr("Размер рассчитан до запуска; изменения исходных файлов могут остановить упаковку."), 0, 20, 356, 566, 40)
		reviewControl(packReviewSave, "BUTTON", tr("Упаковать"), 0x10000|1, 348, 411, 116, 36)
		reviewControl(packReviewCancel, "BUTTON", tr("Отмена"), 0x10000, 472, 411, 114, 36)
		return 0
	case 0x111:
		switch int(w & 0xffff) {
		case packReviewCancel, 2:
			proc(user, "DestroyWindow").Call(h)
		case packReviewSave:
			skip, _, _ := send.Call(packReviewControls[packReviewSkip], 0xf0, 0, 0)
			if skip == 1 {
				answer, _, _ := proc(user, "MessageBoxW").Call(h, ptr(u(tr("Создать архив без антивирусной проверки на свой риск?\n\nЭто не означает, что содержимое безопасно. Проверки путей и целостности остаются включёнными."))), ptr(u("CustomAV")), 0x134)
				if answer != 6 {
					return 0
				}
			}
			packReviewAccepted = true
			packReviewScan = skip != 1
			proc(user, "DestroyWindow").Call(h)
		}
		return 0
	case 0x10:
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 2:
		packReviewWindow = 0
		packReviewControls = nil
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}
func runOwnedModal(hwnd uintptr) {
	defer resumePendingUpdates()
	enable.Call(mainWindow, 0)
	defer func() { enable.Call(mainWindow, 1); proc(user, "SetForegroundWindow").Call(mainWindow) }()
	proc(user, "ShowWindow").Call(hwnd, 5)
	for {
		valid, _, _ := proc(user, "IsWindow").Call(hwnd)
		if valid == 0 {
			break
		}
		var m msg
		r, _, _ := proc(user, "GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			finishModalLoop(int32(r), m.Wparam, hwnd)
			break
		}
		if m.Message == 0x100 && m.Wparam == 27 {
			proc(user, "DestroyWindow").Call(hwnd)
			continue
		}
		handled, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
			proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}
func confirmPackReview(r *packReview) (bool, bool) {
	pendingPackReview = r
	packReviewAccepted = false
	packReviewScan = true
	if !packReviewRegistered {
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), WndProc: syscall.NewCallback(reviewProc), Instance: instance, Background: bg, Class: u("FawuskPackReviewWindow")}
		reg, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl)))
		if reg == 0 {
			return false, true
		}
		packReviewRegistered = true
	}
	var parent rect
	proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&parent)))
	w, h := scaled(624), scaled(500)
	x := parent.Left + (parent.Right-parent.Left-w)/2
	y := parent.Top + (parent.Bottom-parent.Top-h)/2
	hwnd, _, _ := createWindow.Call(1, ptr(u("FawuskPackReviewWindow")), ptr(u(tr("Упаковка — Fawusk"))), 0x00C80000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return false, true
	}
	applyWindowChrome(hwnd)
	runOwnedModal(hwnd)
	return packReviewAccepted, packReviewScan
}
