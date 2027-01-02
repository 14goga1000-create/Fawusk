package main

import (
	"context"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmUpdateCheck       = 0x8004
	wmManualUpdateCheck = 0x8005
)

const (
	updText    = 3001
	updBtnGo   = 3002
	updBtnLate = 3003
)

var (
	updWindow         uintptr
	updRegistered     bool
	updAction         int // 1 update, 2 later
	updInfoToShow     updateInfo
	pendingUpdate     updateInfo
	hasPending        bool
	pendingUpdateMu   sync.Mutex
	manualUpdateMu    sync.Mutex
	manualUpdateInfo  updateInfo
	manualUpdateOK    bool
	manualUpdateErr   error
	manualUpdateValid bool
)

func openUpdateURL(url string) {
	if validateUpdateWebURL(url) != nil {
		return
	}
	proc(shell, "ShellExecuteW").Call(mainWindow, ptr(u("open")), ptr(u(url)), 0, 0, 1)
}

func handleStartupUpdatePrompt() {
	if modalWindowOpen() {
		return
	}
	pendingUpdateMu.Lock()
	info := pendingUpdate
	ok := hasPending
	hasPending = false
	pendingUpdateMu.Unlock()
	if !ok {
		return
	}
	// Re-check snooze state in case the user changed it while the check ran.
	if !shouldPromptUpdate(time.Now(), info, loadUpdateState()) {
		return
	}
	switch showUpdatePrompt(info) {
	case 1:
		runWindowsUpdateInstall(info)
	case 2:
		_ = snoozeUpdate(time.Now(), info)
	}
}

func startupUpdateCheck() {
	pendingUpdateMu.Lock()
	if hasPending {
		pendingUpdateMu.Unlock()
		return
	}
	pendingUpdateMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	info, ok, err := checkLatestUpdate(ctx)
	if err != nil || !ok {
		return
	}
	if !shouldPromptUpdate(time.Now(), info, loadUpdateState()) {
		return
	}
	pendingUpdateMu.Lock()
	pendingUpdate = info
	hasPending = true
	pendingUpdateMu.Unlock()
	proc(user, "PostMessageW").Call(mainWindow, wmUpdateCheck, 0, 0)
}

func updControl(id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0, ptr(u(class)), ptr(u(caption)), 0x40000000|0x10000000|style, uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)), updWindow, uintptr(id), instance, 0)
	send.Call(r, 0x30, font, 1)
	return r
}

func updProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 1:
		updWindow = h
		msg := fmt.Sprintf("%s\n\n%s", tr("Доступна новая версия Fawusk."), fmt.Sprintf(tr("Хотите обновить Fawusk до %s?"), updInfoToShow.Label))
		updControl(updText, "STATIC", msg, 0x1, 24, 18, 408, 96)
		updControl(updBtnGo, "BUTTON", tr("Обновить"), 0x10000|1, 206, 132, 108, 36)
		updControl(updBtnLate, "BUTTON", tr("Позже"), 0x10000, 326, 132, 104, 36)
		return 0
	case 0x111:
		switch int(w & 0xffff) {
		case updBtnGo, 1:
			updAction = 1
			proc(user, "DestroyWindow").Call(h)
		case updBtnLate, 2:
			updAction = 2
			proc(user, "DestroyWindow").Call(h)
		}
		return 0
	case 0x10:
		if updAction == 0 {
			updAction = 2
		}
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 2:
		updWindow = 0
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

// showUpdatePrompt displays the modal update question with Update/Later
// buttons. Returns 1 for update, 2 for later.
func showUpdatePrompt(info updateInfo) int {
	if !updRegistered {
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), WndProc: syscall.NewCallback(updProc), Instance: instance, Background: bg, Class: u("FawuskUpdateWindow")}
		r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl)))
		if r == 0 {
			return 2
		}
		updRegistered = true
	}
	updInfoToShow = info
	updAction = 0
	clientW, clientH := scaled(456), scaled(192)
	wr := rect{0, 0, clientW, clientH}
	proc(user, "AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&wr)), 0x00C80000, 0, 0)
	w, h := wr.Right-wr.Left, wr.Bottom-wr.Top
	x, y := centeredOnWorkArea(w, h)
	mainIconic, _, _ := proc(user, "IsIconic").Call(mainWindow)
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskUpdateWindow")), ptr(u(tr("Обновление Fawusk"))), 0x00C80000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, instance, 0)
	if hwnd == 0 {
		return 2
	}
	applyWindowChrome(hwnd)
	defer resumePendingUpdates()
	enable.Call(mainWindow, 0)
	defer func() {
		enable.Call(mainWindow, 1)
		if mainIconic == 0 {
			forceForegroundWindow(mainWindow)
		}
	}()
	forceForegroundWindow(hwnd)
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
			updAction = 2
			proc(user, "DestroyWindow").Call(hwnd)
			continue
		}
		handled, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
			proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	if updAction == 1 {
		return 1
	}
	return 2
}
