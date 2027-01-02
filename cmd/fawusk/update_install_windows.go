package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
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
	updInstSHA        string
	updInstLabel      string
	updInstPercent    int
	updInstDoneBytes  int64
	updInstTotalBytes int64
	updInstRunning    bool
	updInstInstall    bool
	updInstGen        int64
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
		updInstStatus = updInstControl(updInstStatusID, "STATIC", tr("Загрузка обновления…"), 0, 24, 18, 492, 78)
		updInstBar = updInstControl(updInstBarID, "msctls_progress32", "", 0x1, 24, 104, 492, 18)
		updInstPrimary = updInstControl(updInstPrimaryID, "BUTTON", tr("Загрузка…"), 0x1, 204, 156, 184, 36)
		updInstSecondary = updInstControl(updInstCancelID, "BUTTON", tr("Отмена"), 0x0, 400, 156, 116, 36)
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
		updInstGen++
		cancel := updInstCancel
		updInstCancel = nil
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
	prevCancel := updInstCancel
	updInstCancel = cancel
	updInstGen++
	gen := updInstGen
	updInstRunning = true
	updInstErr = nil
	updInstPath = ""
	updInstSHA = ""
	updInstLabel = info.Label
	updInstPercent = 0
	updInstDoneBytes = 0
	updInstTotalBytes = 0
	updInstInstall = false
	updInstMu.Unlock()
	if prevCancel != nil {
		prevCancel()
	}
	go func() {
		path, sha, err := downloadUpdateInstallerWithHash(ctx, info, func(done, total int64) {
			pct := 0
			if total > 0 {
				pct = int(done * 100 / total)
				if pct > 100 {
					pct = 100
				}
			}
			updInstMu.Lock()
			defer updInstMu.Unlock()
			if updInstGen != gen {
				return
			}
			updInstDoneBytes = done
			updInstTotalBytes = total
			updInstPercent = pct
			proc(user, "PostMessageW").Call(h, wmUpdateDlStatus, uintptr(pct), 0)
		})
		cancel()
		updInstMu.Lock()
		defer updInstMu.Unlock()
		if updInstGen != gen {
			return
		}
		updInstRunning = false
		updInstErr = err
		updInstPath = path
		updInstSHA = sha
		if err == nil {
			updInstPercent = 100
		}
		proc(user, "PostMessageW").Call(h, wmUpdateDlDone, 0, 0)
	}()
}

func launchWindowsUpdateInstaller(path string) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".fawusk-update-*.cmd")
	if err != nil {
		return err
	}
	scriptPath := tmp.Name()
	script := "@echo off\r\n" +
		"ping -n 3 127.0.0.1 >NUL\r\n" +
		"\"" + strings.ReplaceAll(path, "%", "%%") + "\" /S\r\n" +
		"if exist \"%LOCALAPPDATA%\\Programs\\Fawusk\\Fawusk.exe\" start \"\" \"%LOCALAPPDATA%\\Programs\\Fawusk\\Fawusk.exe\"\r\n" +
		"del \"%~f0\" >NUL 2>&1\r\n"
	if _, err = tmp.WriteString(script); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(scriptPath)
		return err
	}
	cmd := exec.Command("cmd.exe", "/D", "/V:OFF", "/C", scriptPath)
	cmd.Env = childEnvWithoutSecrets()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Start(); err != nil {
		_ = os.Remove(scriptPath)
		return err
	}
	_ = cmd.Process.Release()
	shutdownPreviews()
	os.Exit(0)
	return nil
}

func runWindowsUpdateInstall(info updateInfo) bool {
	preview := os.Getenv("FAWUSK_UPDATE_PREVIEW") == "1"
	if !preview && !updateDownloadAvailable(info) {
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
	clientW, clientH := scaled(540), scaled(214)
	wr := rect{0, 0, clientW, clientH}
	proc(user, "AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&wr)), 0x00C80000, 0, 0)
	w, h := wr.Right-wr.Left, wr.Bottom-wr.Top
	x, y := centeredOnWorkArea(w, h)
	mainIconic, _, _ := proc(user, "IsIconic").Call(mainWindow)
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskUpdateDialog")), ptr(u(tr("Обновление Fawusk"))), 0x00C80000,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, instance, 0)
	if hwnd == 0 {
		return false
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

	if preview {
		updInstMu.Lock()
		updInstLabel = info.Label
		updInstErr = nil
		updInstPath = ""
		updInstSHA = ""
		updInstMu.Unlock()
		time.AfterFunc(250*time.Millisecond, func() {
			proc(user, "PostMessageW").Call(hwnd, wmUpdateDlDone, 0, 0)
		})
	} else {
		startWindowsUpdateDownload(hwnd, info)
	}
	forceForegroundWindow(hwnd)
	var m msg
	for {
		alive, _, _ := proc(user, "IsWindow").Call(hwnd)
		if alive == 0 {
			break
		}
		r, _, _ := proc(user, "GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			finishModalLoop(int32(r), m.Wparam, hwnd)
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
	sha := updInstSHA
	dlErr := updInstErr
	updInstMu.Unlock()
	if install && dlErr == nil && path != "" {
		if err := verifyUpdateInstallerHash(path, sha); err != nil {
			message(tr("Обновление Fawusk"), tr("Установщик не найден"), 0x10)
			return false
		}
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
