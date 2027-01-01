package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	exeChoiceView  = 1
	exeChoiceRun   = 2
	peChoiceText   = 5510
	peChoiceView   = 5511
	peChoiceRun    = 5512
	peChoiceCancel = 5513
	peChoiceBody   = 5514
)

var (
	peChoiceRegistered bool
	peChoiceHwnd       uintptr
	peChoiceInArchive  bool
	peChoiceResult     int
)

func peControl(parent uintptr, id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0, ptr(u(class)), ptr(u(caption)), 0x50000000|style, uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)), parent, uintptr(id), 0, 0)
	if r != 0 {
		send.Call(r, 0x30, font, 1)
	}
	return r
}

func peChoiceBodyText() string {
	if peChoiceInArchive {
		return tr("«Открыть как папку» — разобрать PE-структуру (разделы, импорты, экспорт, метаданные, строки) и открыть как обычную папку.\n«Извлечь всё и запустить» — распаковать архив и запустить EXE.")
	}
	return tr("«Открыть как папку» — разобрать PE-структуру (разделы, импорты, экспорт, метаданные, строки) и открыть как обычную папку.\n«Запустить» — запустить EXE внешним приложением.")
}

func peChoiceProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 1:
		peChoiceHwnd = h
		peControl(h, peChoiceText, "STATIC", tr("Этот файл — исполняемый EXE. Что сделать?"), 0, 20, 16, 470, 28)
		peControl(h, peChoiceBody, "STATIC", peChoiceBodyText(), 0, 20, 46, 470, 64)
		peControl(h, peChoiceView, "BUTTON", tr("Открыть как папку"), 0x1, 20, 122, 200, 34)
		runLabel := tr("Запустить")
		if peChoiceInArchive {
			runLabel = tr("Извлечь всё и запустить")
		}
		peControl(h, peChoiceRun, "BUTTON", runLabel, 0, 228, 122, 230, 34)
		peControl(h, peChoiceCancel, "BUTTON", tr("Отмена"), 0, 378, 122, 112, 34)
		proc(user, "SetFocus").Call(peChoiceView)
		return 0
	case 0x111:
		switch int(w & 0xffff) {
		case peChoiceView, 1:
			peChoiceResult = exeChoiceView
			proc(user, "DestroyWindow").Call(h)
		case peChoiceRun:
			peChoiceResult = exeChoiceRun
			proc(user, "DestroyWindow").Call(h)
		case peChoiceCancel, 2:
			peChoiceResult = 0
			proc(user, "DestroyWindow").Call(h)
		}
		return 0
	case 0x10:
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 0x2:
		peChoiceHwnd = 0
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

func askExeAction(inArchive bool) int {
	if busy || mainWindow == 0 || modalWindowOpen() {
		return 0
	}
	if !peChoiceRegistered {
		cl := wc{
			Size:       uint32(unsafe.Sizeof(wc{})),
			WndProc:    syscall.NewCallback(peChoiceProc),
			Instance:   instance,
			Background: bg,
			Class:      u("FawuskExeChoiceWindow"),
		}
		if r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl))); r == 0 {
			return 0
		}
		peChoiceRegistered = true
	}
	peChoiceInArchive = inArchive
	peChoiceResult = 0
	var pr rect
	proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&pr)))
	w, h := scaled(520), scaled(204)
	x := pr.Left + (pr.Right-pr.Left-w)/2
	y := pr.Top + (pr.Bottom-pr.Top-h)/2
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskExeChoiceWindow")), ptr(u(tr("Запуск EXE"))), 0x00C80000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return 0
	}
	applyWindowChrome(hwnd)
	defer resumePendingUpdates()
	enable.Call(mainWindow, 0)
	defer func() {
		enable.Call(mainWindow, 1)
		proc(user, "SetForegroundWindow").Call(mainWindow)
	}()
	proc(user, "ShowWindow").Call(hwnd, 5)
	var msg msg
	for {
		if w, _, _ := proc(user, "IsWindow").Call(hwnd); w == 0 {
			break
		}
		r, _, _ := proc(user, "GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			finishModalLoop(int32(r), msg.Wparam, hwnd)
			break
		}
		if h, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&msg))); h != 0 {
			continue
		}
		proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&msg)))
		proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
		if w, _, _ := proc(user, "IsWindow").Call(hwnd); w == 0 {
			break
		}
	}
	return peChoiceResult
}

func resetPreviewRoots() {
	remaining := previewRoots[:0]
	for _, r := range previewRoots {
		if err := cleanupPreviewRoot(r); err != nil {
			remaining = append(remaining, r)
		}
	}
	previewRoots = remaining
}

func pePlainAction(name string) {
	switch askExeAction(false) {
	case exeChoiceView:
		root, e := createPreviewRoot()
		if e != nil {
			message(tr("Просмотр EXE"), e.Error(), 0x10)
			return
		}
		resetPreviewRoots()
		previewRoots = append(previewRoots, root)
		base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
		viewDir := filepath.Join(root, peSafeName(base))
		if e := extractPEFolder(name, viewDir); e != nil {
			_ = cleanupPreviewRoot(root)
			message(tr("Просмотр EXE"), e.Error(), 0x10)
			return
		}
		openPath(viewDir)
	case exeChoiceRun:
		openExternal(name)
	}
}

func peArchiveAction(name string) {
	switch askExeAction(true) {
	case exeChoiceView:
		doPEViewInArchive(name)
	case exeChoiceRun:
		doRunExeFromArchive(name)
	}
}

func doPEViewInArchive(name string) {
	if busy || name == "" || !securityActionAllowed(tr("Просмотр EXE")) {
		return
	}
	root, e := createPreviewRoot()
	if e != nil {
		message(tr("Просмотр EXE"), e.Error(), 0x10)
		return
	}
	resetPreviewRoots()
	previewRoots = append(previewRoots, root)
	approved := avResult{}
	if currentAV != nil {
		approved = *currentAV
	}
	hasConsent := currentConsent != nil
	var consent avConsent
	if hasConsent {
		consent = *currentConsent
	}
	archive := currentPath
	password := activeArchivePassword
	ctx, cancel := context.WithCancel(context.Background())
	cancelWork = cancel
	taskKind = "peview"
	ctx = startUIWork(ctx, "prepare")
	if password != "" {
		ctx = withFAW4Options(ctx, faw4Options{Password: password})
	}
	setBusy(true)
	status(tr("Извлечение EXE из архива…"))
	go func() {
		var p string
		var e error
		if hasConsent {
			p, e = securePreviewRawWithConsent(ctx, archive, name, root, approved, consent, notify)
		} else {
			p, e = securePreviewRaw(ctx, archive, name, root, approved, notify)
		}
		if e == nil && !peHeadMZ(p) {
			e = errors.New(tr("Файл не является PE-исполняемым (нет сигнатуры MZ)"))
		}
		viewDir := ""
		if e == nil {
			viewDir = filepath.Join(root, "pe")
			e = extractPEFolder(p, viewDir)
		}
		if e != nil {
			_ = cleanupPreviewRoot(root)
		}
		mu.Lock()
		statusUpdates = append(statusUpdates, uiUpdate{done: true, err: e, path: viewDir, peView: true})
		mu.Unlock()
		post.Call(mainWindow, wmUpdate, 0, 0)
	}()
}

func doRunExeFromArchive(name string) {
	if busy || name == "" || !securityActionAllowed(tr("Извлечь всё и запустить EXE")) {
		return
	}
	root, e := createPreviewRoot()
	if e != nil {
		message(tr("Извлечь всё и запустить EXE"), e.Error(), 0x10)
		return
	}
	resetPreviewRoots()
	previewRoots = append(previewRoots, root)
	dest := filepath.Join(root, "content")
	archive := currentPath
	password := activeArchivePassword
	ctx, cancel := context.WithCancel(context.Background())
	cancelWork = cancel
	taskKind = "runexe"
	ctx = startUIWork(ctx, "prepare")
	if password != "" {
		ctx = withFAW4Options(ctx, faw4Options{Password: password})
	}
	setBusy(true)
	status(tr("Распаковка архива перед запуском EXE…"))
	hasConsent := currentConsent != nil
	var consent avConsent
	if currentConsent != nil {
		consent = *currentConsent
	}
	go func() {
		var res avResult
		var e error
		if hasConsent {
			res, e = secureUnpackWithConsent(ctx, archive, dest, consent, notify)
		} else {
			res, e = secureUnpack(ctx, archive, dest, notify)
		}
		exe := filepath.Join(dest, filepath.FromSlash(name))
		if e == nil {
			if st, se := os.Lstat(exe); se != nil || !st.Mode().IsRegular() {
				e = errors.New(tr("EXE не найден после распаковки"))
			}
		}
		if e != nil {
			_ = cleanupPreviewRoot(root)
		}
		mu.Lock()
		u := uiUpdate{done: true, err: e, path: exe, runExe: e == nil}
		if e == nil {
			u.av = &res
		}
		statusUpdates = append(statusUpdates, u)
		mu.Unlock()
		post.Call(mainWindow, wmUpdate, 0, 0)
	}()
}
