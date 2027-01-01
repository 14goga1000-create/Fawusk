package main

import (
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	f4ModePack     = 1
	f4ModePassword = 2

	f4IDPass = 5101
	f4IDRec  = 5102
	f4IDVol  = 5103
	f4IDOK   = 5110
	f4IDX    = 5111
)

var (
	f4Registered bool
	f4Hwnd       uintptr
	f4Mode       int
	f4CtrlPass   uintptr
	f4CtrlRec    uintptr
	f4CtrlVol    uintptr

	f4ResultPassword string
	f4ResultRecovery int
	f4ResultVolumeMB int
	f4OK             bool
)

func f4Control(id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0x0, ptr(u(class)), ptr(u(caption)), 0x50000000|style,
		uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)), f4Hwnd, uintptr(id), 0, 0)
	if r != 0 {
		send.Call(r, 0x30, font, 1)
	}
	return r
}

func f4Text(h uintptr) string {
	n, _, _ := proc(user, "GetWindowTextLengthW").Call(h)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+2)
	proc(user, "GetWindowTextW").Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func f4Proc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x1:
		f4Hwnd = h
		if f4Mode == f4ModePack {
			f4Control(0, "STATIC", tr("Пароль (пусто — без шифрования):"), 0, 18, 16, 380, 20)
			f4CtrlPass = f4Control(f4IDPass, "EDIT", "", 0x80|0x20, 18, 38, 380, 24)
			f4Control(0, "STATIC", tr("Восстановление, % (0 — выкл.):"), 0, 18, 74, 380, 20)
			f4CtrlRec = f4Control(f4IDRec, "COMBOBOX", "", 0x3|0x10000|0x00200000, 18, 96, 180, 180)
			for _, s := range []string{"0%", "1%", "2%", "3%", "5%"} {
				send.Call(f4CtrlRec, 0x143, 0, ptr(u(s)))
			}
			send.Call(f4CtrlRec, 0x14e, 0, 0)
			f4Control(0, "STATIC", tr("Размер тома, МБ (0 — один файл):"), 0, 18, 132, 300, 20)
			f4CtrlVol = f4Control(f4IDVol, "EDIT", "", 0x80, 18, 154, 120, 24)
			setText.Call(f4CtrlVol, ptr(u("0")))
			f4Control(f4IDOK, "BUTTON", tr("ОК"), 0x1, 240, 200, 76, 28)
			f4Control(f4IDX, "BUTTON", tr("Отмена"), 0x0, 322, 200, 76, 28)
		} else {
			f4Control(0, "STATIC", tr("Введите пароль архива:"), 0, 18, 16, 330, 20)
			f4CtrlPass = f4Control(f4IDPass, "EDIT", "", 0x80|0x20, 18, 40, 330, 24)
			f4Control(f4IDOK, "BUTTON", tr("ОК"), 0x1, 190, 76, 76, 28)
			f4Control(f4IDX, "BUTTON", tr("Отмена"), 0x0, 272, 76, 76, 28)
		}
		proc(user, "SetFocus").Call(f4CtrlPass)
		return 0
	case 0x111:
		switch int(w & 0xffff) {
		case f4IDOK, 1:
			f4ResultPassword = f4Text(f4CtrlPass)
			f4ResultRecovery = 0
			f4ResultVolumeMB = 0
			if f4Mode == f4ModePack {
				idx, _, _ := send.Call(f4CtrlRec, 0x147, 0, 0)
				recs := []int{0, 1, 2, 3, 5}
				if int(idx) >= 0 && int(idx) < len(recs) {
					f4ResultRecovery = recs[int(idx)]
				}
				vol, e := strconv.Atoi(strings.TrimSpace(f4Text(f4CtrlVol)))
				if e != nil || vol < 0 {
					vol = 0
				}
				if vol > 1<<20 {
					vol = 1 << 20
				}
				f4ResultVolumeMB = vol
			}
			f4OK = true
			proc(user, "DestroyWindow").Call(h)
			return 0
		case f4IDX, 2:
			proc(user, "DestroyWindow").Call(h)
			return 0
		}
	case 0x10:
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 0x2:
		f4Hwnd = 0
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

// faw4OptionsDialog shows the modal FAW 4 options dialog (password, recovery
// percent, volume size). ok is false when the user cancels.
func faw4OptionsDialog() (pw string, recovery, volumeMB int, ok bool) {
	if busy || modalWindowOpen() {
		return "", 0, 0, false
	}
	if !f4Registered {
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), WndProc: syscall.NewCallback(f4Proc), Instance: instance, Background: bg, Class: u("FawuskFaw4Dialog")}
		r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl)))
		if r == 0 {
			return "", 0, 0, false
		}
		f4Registered = true
	}
	f4Mode = f4ModePack
	f4OK = false
	var parent rect
	proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&parent)))
	w, h := scaled(420), scaled(278)
	x := parent.Left + (parent.Right-parent.Left-w)/2
	y := parent.Top + (parent.Bottom-parent.Top-h)/2
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskFaw4Dialog")), ptr(u(tr("FAW — параметры архива"))), 0x00C80000,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return "", 0, 0, false
	}
	applyWindowChrome(hwnd)
	defer resumePendingUpdates()
	enable.Call(mainWindow, 0)
	defer func() { enable.Call(mainWindow, 1); proc(user, "SetForegroundWindow").Call(mainWindow) }()
	proc(user, "ShowWindow").Call(hwnd, 5)
	f4ResultPassword, f4ResultRecovery, f4ResultVolumeMB = "", 0, 0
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
		handled, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m)))
		if handled != 0 {
			continue
		}
		proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
	pw = f4ResultPassword
	f4ResultPassword = ""
	return pw, f4ResultRecovery, f4ResultVolumeMB, f4OK
}

// askArchivePassword prompts for a single password (modal).
func askArchivePassword() (string, bool) {
	if busy || modalWindowOpen() {
		return "", false
	}
	if !f4Registered {
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), WndProc: syscall.NewCallback(f4Proc), Instance: instance, Background: bg, Class: u("FawuskFaw4Dialog")}
		r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl)))
		if r == 0 {
			return "", false
		}
		f4Registered = true
	}
	f4Mode = f4ModePassword
	f4OK = false
	var parent rect
	proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&parent)))
	w, h := scaled(366), scaled(146)
	x := parent.Left + (parent.Right-parent.Left-w)/2
	y := parent.Top + (parent.Bottom-parent.Top-h)/2
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskFaw4Dialog")), ptr(u(tr("Пароль архива"))), 0x00C80000,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return "", false
	}
	applyWindowChrome(hwnd)
	defer resumePendingUpdates()
	enable.Call(mainWindow, 0)
	defer func() { enable.Call(mainWindow, 1); proc(user, "SetForegroundWindow").Call(mainWindow) }()
	f4ResultPassword = ""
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
		handled, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m)))
		if handled != 0 {
			continue
		}
		proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
	if !f4OK {
		return "", false
	}
	pw := f4ResultPassword
	f4ResultPassword = ""
	return pw, true
}
