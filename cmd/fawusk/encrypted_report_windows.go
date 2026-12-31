package main

// CustomAV Faw Edition 0.5.1 — Windows GUI glue for encrypted reports.
// Ordinary JSON export (security_windows.go: saveAVReport) stays unchanged
// and remains the default. These actions add explicit encrypted save/open.

import (
	"bytes"
	"path/filepath"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

const (
	encOkID       = 1 // IDOK
	encCancelID   = 2 // IDCANCEL
	encEditPass   = 3001
	encEditRepeat = 3002
)

var (
	encDialogWindow          uintptr
	encDialogControls        map[int]uintptr
	encDialogAccepted        bool
	encDialogPassword        []byte
	encDialogConfirm         bool
	encDialogClassRegistered bool
)

func encDialogHeight(confirm bool) int {
	if confirm {
		return 342
	}
	return 272
}

func encControl(parent uintptr, id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0, ptr(u(class)), ptr(u(caption)), 0x50000000|style, uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)), parent, uintptr(id), instance, 0)
	if id > 0 {
		encDialogControls[id] = r
	}
	send.Call(r, 0x30, font, 1)
	return r
}

func encMessage(parent uintptr, body string) {
	proc(user, "MessageBoxW").Call(parent, ptr(u(body)), ptr(u(tr("Зашифрованный отчёт"))), 0x30)
}

// encDialogAccept validates the fields and closes the dialog with the password.
func encDialogAccept(h uintptr) {
	edit := encDialogControls[encEditPass]
	var password []byte
	if edit != 0 {
		password = []byte(text(edit))
	}
	if len(password) == 0 {
		encMessage(h, tr("Введите пароль."))
		proc(user, "SetFocus").Call(edit)
		return
	}
	if !utf8.Valid(password) || utf8.RuneCount(password) < avReportMinPasswordLen {
		clear(password)
		encMessage(h, tr("Пароль слишком короткий: нужно не меньше 8 символов."))
		proc(user, "SetFocus").Call(edit)
		return
	}
	if len(password) > avReportMaxPasswordLen {
		clear(password)
		encMessage(h, tr("Пароль слишком длинный (максимум 4096 байт)."))
		proc(user, "SetFocus").Call(edit)
		return
	}
	if encDialogConfirm {
		again := []byte(text(encDialogControls[encEditRepeat]))
		same := bytes.Equal(password, again)
		clear(again)
		if !same {
			clear(password)
			encMessage(h, tr("Пароли не совпадают."))
			proc(user, "SetFocus").Call(encDialogControls[encEditRepeat])
			return
		}
	}
	// Do not leave the typed password visible in the edit control.
	setText.Call(edit, ptr(u("")))
	if encDialogConfirm && encDialogControls[encEditRepeat] != 0 {
		setText.Call(encDialogControls[encEditRepeat], ptr(u("")))
	}
	encDialogPassword = password
	encDialogAccepted = true
	proc(user, "DestroyWindow").Call(h)
}

func encDialogProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 1: // WM_CREATE
		encDialogWindow = h
		encDialogControls = map[int]uintptr{}
		encControl(h, 0, "STATIC", tr("Пароль шифрует отчёт (AES-256-GCM, PBKDF2-HMAC-SHA256, 200 000 итераций).\nПароль не сохраняется в файле, настройках и журнале.\nЗабытый пароль восстановить нельзя."), 0, 24, 18, 572, 74)
		encControl(h, 0, "STATIC", tr("Пароль"), 0, 24, 104, 300, 22)
		encControl(h, encEditPass, "EDIT", "", 0x00800000|0x0080|0x0020|0x10000, 24, 130, 572, 28)
		buttonY := 190
		if encDialogConfirm {
			encControl(h, 0, "STATIC", tr("Повторите пароль"), 0, 24, 172, 300, 22)
			encControl(h, encEditRepeat, "EDIT", "", 0x00800000|0x0080|0x0020|0x10000, 24, 198, 572, 28)
			buttonY = 250
		}
		caption := tr("Открыть")
		if encDialogConfirm {
			caption = tr("Зашифровать")
		}
		encControl(h, encOkID, "BUTTON", caption, 0x00010001, 372, buttonY, 108, 36)
		encControl(h, encCancelID, "BUTTON", tr("Отмена"), 0x00010000, 488, buttonY, 108, 36)
		return 0
	case 0x111: // WM_COMMAND
		switch int(w & 0xffff) {
		case encOkID:
			encDialogAccept(h)
		case encCancelID:
			proc(user, "DestroyWindow").Call(h)
		}
		return 0
	case 0x10: // WM_CLOSE
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 2: // WM_DESTROY
		encDialogWindow = 0
		encDialogControls = nil
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

// promptAVReportPassword shows a modal password dialog owned by the main
// window and returns UTF-8 password bytes. The caller must clear() them.
// confirm=true adds a "repeat password" field for new encryptions.
func promptAVReportPassword(title string, confirm bool) ([]byte, bool) {
	if instance == 0 || createWindow.Find() != nil {
		return nil, false
	}
	if !encDialogClassRegistered {
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), WndProc: syscall.NewCallback(encDialogProc), Instance: instance, Background: bg, Class: u("FawuskReportPasswordWindow")}
		r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl)))
		if r == 0 {
			return nil, false
		}
		encDialogClassRegistered = true
	}
	encDialogAccepted = false
	encDialogPassword = nil
	encDialogConfirm = confirm
	encDialogControls = map[int]uintptr{}
	width, height := scaled(620), scaled(encDialogHeight(confirm))
	var x, y int32
	if mainWindow != 0 {
		var parent rect
		proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&parent)))
		x = parent.Left + (parent.Right-parent.Left-width)/2
		y = parent.Top + (parent.Bottom-parent.Top-height)/2
	}
	hwnd, _, _ := createWindow.Call(0, ptr(u("FawuskReportPasswordWindow")), ptr(u(title)), 0x00C80000, uintptr(x), uintptr(y), uintptr(width), uintptr(height), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return nil, false
	}
	applyWindowChrome(hwnd)
	defer resumePendingUpdates()
	if mainWindow != 0 {
		enable.Call(mainWindow, 0)
	}
	defer func() {
		if mainWindow != 0 {
			enable.Call(mainWindow, 1)
			proc(user, "SetForegroundWindow").Call(mainWindow)
		}
	}()
	proc(user, "ShowWindow").Call(hwnd, 5)
	if edit := encDialogControls[encEditPass]; edit != 0 {
		proc(user, "SetFocus").Call(edit)
	}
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
		if m.Message == 0x100 && m.Wparam == 0x0d { // VK_RETURN
			encDialogAccept(hwnd)
			continue
		}
		if m.Message == 0x100 && m.Wparam == 0x1b { // VK_ESCAPE
			proc(user, "DestroyWindow").Call(hwnd)
			continue
		}
		handled, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
			proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	password := encDialogPassword
	encDialogPassword = nil
	return password, encDialogAccepted
}

// saveEncryptedAVReport is the menu action for an explicit encrypted export.
// The ordinary JSON item (saveAVReport) remains the default.
func saveEncryptedAVReport() {
	if busy || currentAV == nil {
		return
	}
	title := tr("Сохранить зашифрованный отчёт CustomAV")
	password, ok := promptAVReportPassword(title, true)
	if !ok {
		return
	}
	defer clear(password)
	p := fileDialog(true, false, tr("Зашифрованный отчёт FAWSEC1|*.fawsec||"), title, filepath.Join(filepath.Dir(currentPath), "Fawusk-CustomAV-report.fawsec"), "fawsec")
	if len(p) == 0 {
		return
	}
	if err := saveEncryptedAVReportFile(p[0], currentAV, password); err != nil {
		message(tr("Зашифрованный отчёт"), avReportErrorText(err), 0x10)
		return
	}
	status(tr("Зашифрованный отчёт FAWSEC1 сохранён"))
}

// openEncryptedAVReport decrypts a report into memory and shows its summary.
// It never writes the decrypted report to disk.
func openEncryptedAVReport() {
	if busy {
		return
	}
	p := fileDialog(false, false, tr("Зашифрованный отчёт FAWSEC1|*.fawsec||"), tr("Открыть зашифрованный отчёт CustomAV"), "", "")
	if len(p) == 0 {
		return
	}
	blob, err := readAVReportEnvelopeFile(p[0])
	if err != nil {
		message(tr("Зашифрованный отчёт"), avReportErrorText(err), 0x10)
		return
	}
	defer clear(blob)
	if !isAVReportEnvelope(blob) {
		message(tr("Зашифрованный отчёт"), avReportErrorText(errAVReportNotEnvelope), 0x10)
		return
	}
	password, ok := promptAVReportPassword(tr("Открыть зашифрованный отчёт CustomAV"), false)
	if !ok {
		return
	}
	defer clear(password)
	report, err := decryptAVReport(blob, password)
	if err != nil {
		message(tr("Зашифрованный отчёт"), avReportErrorText(err), 0x30)
		return
	}
	message(tr("Отчёт CustomAV (расшифрован)"), report.summary(), 0x40)
}
