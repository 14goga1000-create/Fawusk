package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"unsafe"
)

const (
	wmStartUpdateInstall = 0x8006
	wmUpdateDlStatus     = 0x8010
	wmUpdateDlDone       = 0x8011

	updInstStatusID  = 6101
	updInstBarID     = 6102
	updInstPrimaryID = 6103
	updInstCancelID  = 6104
)

var (
	updInstRegistered bool
	updInstHwnd       uintptr
	updInstStatus     uintptr
	updInstBar        uintptr
	updInstPrimary    uintptr
	updInstSecondary  uintptr
	updInstCancel     context.CancelFunc
	updInstMu         sync.Mutex
	updInstErr        error
	updInstPath       string
	updInstLabel      string
	updInstPercent    int
	updInstDoneBytes  int64
	updInstTotalBytes int64
	updInstRunning    bool
	updInstInstall    bool
	updPendingInfo    updateInfo
	updPendingOK      bool
	updPendingMu      sync.Mutex
)

func updInstControl(id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0, ptr(u(class)), ptr(u(caption)), 0x50000000|style,
		uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)),
		updInstHwnd, uintptr(id), instance, 0)
	if r != 0 {
		send.Call(r, 0x30, font, 1)
	}
	return r
}

func updFormatMB(n int64) string {
	if n < 0 {
		n = 0
	}
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f МБ", float64(n)/float64(1<<20))
	}
	return fmt.Sprintf("%d КБ", n>>10)
}

func updInstProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x1:
		updInstHwnd = h
		updInstStatus = updInstControl(updInstStatusID, "STATIC", tr("Загрузка обновления…"), 0, 22, 18, 456, 48)
		updInstBar = updInstControl(updInstBarID, "msctls_progress32", "", 0x1, 22, 68, 456, 18)
		updInstPrimary = updInstControl(updInstPrimaryID, "BUTTON", tr("Загрузка…"), 0x1, 218, 108, 130, 32)
		updInstSecondary = updInstControl(updInstCancelID, "BUTTON", tr("Отмена"), 0x0, 356, 108, 120, 32)
		enable.Call(updInstPrimary, 0)
		return 0
	case wmUpdateDlStatus:
		updInstMu.Lock()
		pct := updInstPercent
		done := updInstDoneBytes
		total := updInstTotalBytes
		updInstMu.Unlock()
		send.Call(updInstBar, 0x402, uintptr(pct), 0)
		if total > 0 {
			setText.Call(updInstStatus, ptr(u(fmt.Sprintf("%s %d%% (%s / %s)", tr("Скачивание обновления…"), pct, updFormatMB(done), updFormatMB(total)))))
		} else {
			setText.Call(updInstStatus, ptr(u(fmt.Sprintf("%s %s", tr("Скачивание обновления…"), updFormatMB(done)))))
		}
		return 0
	case wmUpdateDlDone:
		updInstMu.Lock()
		dlErr := updInstErr
		label := updInstLabel
		updInstMu.Unlock()
		if dlErr != nil {
			setText.Call(updInstStatus, ptr(u(fmt.Sprintf("%s\r\n%s", tr("Не удалось скачать обновление:"), dlErr.Error()))))
			enable.Call(updInstPrimary, 0)
			setText.Call(updInstPrimary, ptr(u(tr("Ошибка"))))
			setText.Call(updInstSecondary, ptr(u(tr("Закрыть"))))
			return 0
		}
		send.Call(updInstBar, 0x402, 100, 0)
		msg := fmt.Sprintf(tr("Обновление %s скачано и проверено. Fawusk закроется, установится новая версия и откроется снова."), label)
		setText.Call(updInstStatus, ptr(u(msg)))
		enable.Call(updInstPrimary, 1)
		setText.Call(updInstPrimary, ptr(u(tr("Установить и закрыть"))))
		setText.Call(updInstSecondary, ptr(u(tr("Позже"))))
		return 0
	case 0x111:
		switch int(w & 0xffff) {
		case updInstPrimaryID:
			updInstMu.Lock()
			running := updInstRunning
			dlErr := updInstErr
			path := updInstPath
			if !running && dlErr == nil && path != "" {
				updInstInstall = true
			}
			updInstMu.Unlock()
			if !running && dlErr == nil && path != "" {
				proc(user, "DestroyWindow").Call(h)
			}
		case updInstCancelID, 2:
			proc(user, "DestroyWindow").Call(h)
		}
		return 0
	case 0x10:
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 0x2:
		updInstMu.Lock()
		cancel := updInstCancel
		updInstRunning = false
		updInstMu.Unlock()
		if cancel != nil {
			cancel()
		}
		updInstHwnd = 0
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

func startWindowsUpdateDownload(h uintptr, info updateInfo) {
	ctx, cancel := context.WithCancel(context.Background())
	updInstMu.Lock()
	updInstCancel = cancel
	updInstRunning = true
	updInstErr = nil
	updInstPath = ""
	updInstLabel = info.Label
	updInstPercent = 0
	updInstDoneBytes = 0
	updInstTotalBytes = 0
	updInstInstall = false
	updInstMu.Unlock()
	go func() {
		path, err := downloadUpdateInstaller(ctx, info, func(done, total int64) {
			pct := 0
			if total > 0 {
				pct = int(done * 100 / total)
				if pct > 100 {
					pct = 100
				}
			}
			updInstMu.Lock()
			updInstDoneBytes = done
			updInstTotalBytes = total
			updInstPercent = pct
			updInstMu.Unlock()
			proc(user, "PostMessageW").Call(h, wmUpdateDlStatus, uintptr(pct), 0)
		})
		cancel()
		updInstMu.Lock()
		updInstRunning = false
		updInstErr = err
		updInstPath = path
		if err == nil {
			updInstPercent = 100
		}
		updInstMu.Unlock()
		proc(user, "PostMessageW").Call(h, wmUpdateDlDone, 0, 0)
	}()
}

func launchWindowsUpdateInstaller(path string) error {
	dir := filepath.Dir(path)
	scriptPath := filepath.Join(dir, "install-update.cmd")
	script := "@echo off\r\n" +
		"ping -n 3 127.0.0.1 >NUL\r\n" +
		"\"" + path + "\" /S\r\n" +
		"if exist \"%LOCALAPPDATA%\\Programs\\Fawusk\\Fawusk.exe\" start \"\" \"%LOCALAPPDATA%\\Programs\\Fawusk\\Fawusk.exe\"\r\n" +
		"del \"%~f0\" >NUL 2>&1\r\n"
	if err := os.WriteFile(scriptPath, []byte(script), 0600); err != nil {
		return err
	}
	cmd := exec.Command("cmd.exe", "/D", "/C", scriptPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	shutdownPreviews()
	os.Exit(0)
	return nil
}

func runWindowsUpdateInstall(info updateInfo) bool {
	if !updateDownloadAvailable(info) {
		openUpdateURL(info.URL)
		return false
	}
	if updInstHwnd != 0 {
		return false
	}
	if !updInstRegistered {
		cl := wc{
			Size:       uint32(unsafe.Sizeof(wc{})),
			WndProc:    syscall.NewCallback(updInstProc),
			Instance:   instance,
			Background: bg,
			Class:      u("FawuskUpdateDialog"),
		}
		if r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl))); r == 0 {
			return false
		}
		updInstRegistered = true
	}
	parentRect := rect{}
	_, _, _ = proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&parentRect)))
	w, h := scaled(500), scaled(162)
	x := int(parentRect.Left) + (int(parentRect.Right-parentRect.Left)-int(w))/2
	y := int(parentRect.Top) + (int(parentRect.Bottom-parentRect.Top)-int(h))/2
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskUpdateDialog")), ptr(u(tr("Обновление Fawusk"))), 0x00C80000,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return false
	}
	applyWindowChrome(hwnd)
	enable.Call(mainWindow, 0)
	defer func() {
		enable.Call(mainWindow, 1)
	}()

	startWindowsUpdateDownload(hwnd, info)
	proc(user, "ShowWindow").Call(hwnd, 5)
	var m msg
	for {
		alive, _, _ := proc(user, "IsWindow").Call(hwnd)
		if alive == 0 {
			break
		}
		r, _, _ := proc(user, "GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if handled, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m))); handled != 0 {
			continue
		}
		proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
	}
	updInstMu.Lock()
	install := updInstInstall
	path := updInstPath
	dlErr := updInstErr
	updInstMu.Unlock()
	if install && dlErr == nil && path != "" {
		if err := launchWindowsUpdateInstaller(path); err != nil {
			message(tr("Обновление Fawusk"), fmt.Sprintf("%s\r\n%s", tr("Не удалось запустить установщик:"), err.Error()), 0x10)
		}
	}
	return install
}

func queueWindowsUpdateInstall(info updateInfo) {
	updPendingMu.Lock()
	updPendingInfo = info
	updPendingOK = true
	updPendingMu.Unlock()
	proc(user, "PostMessageW").Call(mainWindow, wmStartUpdateInstall, 0, 0)
}

func runQueuedWindowsUpdateInstall() {
	updPendingMu.Lock()
	info := updPendingInfo
	ok := updPendingOK
	updPendingOK = false
	updPendingMu.Unlock()
	if !ok {
		return
	}
	runWindowsUpdateInstall(info)
}
