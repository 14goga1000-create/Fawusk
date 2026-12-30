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
	peIDText       = 5501
	peIDCopy       = 5502
	peIDClose      = 5503
	peChoiceText   = 5510
	peChoiceView   = 5511
	peChoiceRun    = 5512
	peChoiceCancel = 5513
)

var (
	peViewRegistered   bool
	peViewHwnd         uintptr
	peViewEdit         uintptr
	peViewReport       string
	peChoiceRegistered bool
	peChoiceHwnd       uintptr
	peChoiceInArchive  bool
	peChoiceResult     int
)

func peControl(parent uintptr, id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	h1, _, _ := createWindow.Call(0x0, ptr(u(class)), ptr(u(caption)), 0x50000000|style, uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)), parent, uintptr(id), 0, 0)
	if h1 != 0 {
		send.Call(h1, 0x30, font, 1)
	}
	return h1
}

func peViewProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x1: // WM_CREATE
		peViewHwnd = h
		peControl(h, 0, "STATIC", tr("Содержимое PE-файла (заголовки, секции, импорт, экспорт, ресурсы и строки):"), 0, 18, 14, 850, 24)
		style := uintptr(0x4 | 0x800 | 0x40 | 0x80 | 0x200000 | 0x100000 | 0x10000)
		peViewEdit = peControl(h, peIDText, "EDIT", peViewReport, style, 18, 44, 864, 520)
		peControl(h, peIDCopy, "BUTTON", tr("Копировать отчёт"), 0x10000, 18, 576, 170, 34)
		peControl(h, peIDClose, "BUTTON", tr("Закрыть"), 0x10000, 760, 576, 122, 34)
		send.Call(peViewEdit, 0x30, font, 1)
		return 0
	case 0x111: // WM_COMMAND
		id := int(w & 0xffff)
		switch id {
		case peIDClose, 2:
			proc(user, "DestroyWindow").Call(h)
		case peIDCopy:
			if e := clipboardText(peViewReport); e != nil {
				message(tr("Просмотр EXE"), e.Error(), 0x30)
			}
		}
		return 0
	case 0x10: // WM_CLOSE
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 0x2: // WM_DESTROY
		peViewHwnd = 0
		peViewEdit = 0
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

func showPEViewerText(title, report string) {
	if mainWindow == 0 || peViewHwnd != 0 {
		return
	}
	if !peViewRegistered {
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), WndProc: syscall.NewCallback(peViewProc), Instance: instance, Background: bg, Class: u("FawuskPEViewerWindow")}
		if r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl))); r == 0 {
			message(tr("Просмотр EXE"), tr("Не удалось открыть окно просмотра PE"), 0x10)
			return
		}
		peViewRegistered = true
	}
	peViewReport = report
	var pr rect
	proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&pr)))
	w := scaled(900)
	h := scaled(648)
	x := pr.Left + (pr.Right-pr.Left-w)/2
	y := pr.Top + (pr.Bottom-pr.Top-h)/2
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskPEViewerWindow")), ptr(u(title)), 0x00C80000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		message(tr("Просмотр EXE"), tr("Не удалось открыть окно просмотра PE"), 0x10)
		return
	}
	applyWindowChrome(hwnd)
	enable.Call(mainWindow, 0)
	defer func() {
		enable.Call(mainWindow, 1)
		proc(user, "SetForegroundWindow").Call(mainWindow)
	}()
	proc(user, "ShowWindow").Call(hwnd, 5)
	var msg1 msg
	for {
		alive, _, _ := proc(user, "IsWindow").Call(hwnd)
		if alive == 0 {
			break
		}
		r, _, _ := proc(user, "GetMessageW").Call(uintptr(unsafe.Pointer(&msg1)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if r1, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&msg1))); r1 != 0 {
			continue
		}
		proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&msg1)))
		proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg1)))
	}
}

func showPEViewerFile(path string) {
	title := tr("Просмотр EXE — ") + filepath.Base(path)
	report, e := inspectPEFile(path)
	if e != nil {
		message(tr("Просмотр EXE"), tr("Не удалось разобрать PE-файл: ")+e.Error(), 0x10)
		return
	}
	showPEViewerText(title, formatPEInspectionText(report))
}

func peChoiceProc(h, m, w, l uintptr) uintptr {
	switch m {
	case 0x1:
		peChoiceHwnd = h
		text := tr("Этот файл — исполняемый EXE. Что сделать?")
		runLabel := tr("Запустить")
		body := tr("«Посмотреть содержимое» — встроенный просмотр PE: заголовки, секции, импорт, экспорт, ресурсы и строки.\n«Запустить» — открыть EXE обычным способом (Windows запустит его на выполнение).")
		if peChoiceInArchive {
			runLabel = tr("Извлечь всё и запустить")
			body = tr("«Посмотреть содержимое» — встроенный просмотр PE без запуска.\n«Извлечь всё и запустить» — распаковать архив во временную папку и запустить этот EXE.")
		}
		peControl(h, 0, "STATIC", text, 0, 20, 16, 470, 28)
		peControl(h, 0, "STATIC", body, 0, 20, 48, 470, 60)
		peControl(h, peChoiceView, "BUTTON", tr("Посмотреть содержимое"), 0x10000, 20, 122, 200, 34)
		if peChoiceInArchive {
			peControl(h, peChoiceRun, "BUTTON", runLabel, 0x10000, 228, 122, 230, 34)
		} else {
			peControl(h, peChoiceRun, "BUTTON", runLabel, 0x10000, 228, 122, 140, 34)
		}
		peControl(h, peChoiceCancel, "BUTTON", tr("Отмена"), 0x10000, 378, 122, 112, 34)
		return 0
	case 0x111:
		switch int(w & 0xffff) {
		case peChoiceView:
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
		peChoiceResult = 0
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
	if busy || mainWindow == 0 || peChoiceHwnd != 0 {
		return 0
	}
	if !peChoiceRegistered {
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), WndProc: syscall.NewCallback(peChoiceProc), Instance: instance, Background: bg, Class: u("FawuskExeChoiceWindow")}
		if r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl))); r == 0 {
			return 0
		}
		peChoiceRegistered = true
	}
	peChoiceInArchive = inArchive
	peChoiceResult = 0
	var pr rect
	proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&pr)))
	w := scaled(520)
	h := scaled(204)
	x := pr.Left + (pr.Right-pr.Left-w)/2
	y := pr.Top + (pr.Bottom-pr.Top-h)/2
	title := tr("Запуск EXE")
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskExeChoiceWindow")), ptr(u(title)), 0x00C80000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return 0
	}
	applyWindowChrome(hwnd)
	enable.Call(mainWindow, 0)
	defer func() {
		enable.Call(mainWindow, 1)
		proc(user, "SetForegroundWindow").Call(mainWindow)
	}()
	proc(user, "ShowWindow").Call(hwnd, 5)
	var msg1 msg
	for {
		alive, _, _ := proc(user, "IsWindow").Call(hwnd)
		if alive == 0 {
			break
		}
		r, _, _ := proc(user, "GetMessageW").Call(uintptr(unsafe.Pointer(&msg1)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if r1, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&msg1))); r1 != 0 {
			continue
		}
		proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&msg1)))
		proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg1)))
	}
	return peChoiceResult
}

// doPEViewInArchive extracts one EXE entry for read-only PE inspection.
func doPEViewInArchive(name string) {
	if busy {
		return
	}
	if !securityActionAllowed(tr("Просмотр EXE")) {
		return
	}
	if strings.TrimSpace(name) == "" {
		return
	}
	remaining := previewRoots[:0]
	for _, r := range previewRoots {
		if e := os.RemoveAll(r); e == nil {
			continue
		}
		remaining = append(remaining, r)
	}
	previewRoots = remaining
	root, e := os.MkdirTemp("", "fawusk-pe-*")
	if e != nil {
		message(tr("Просмотр EXE"), e.Error(), 0x10)
		return
	}
	previewRoots = append(previewRoots, root)
	approved := avResult{}
	if currentAV != nil {
		approved = *currentAV
	}
	var consent *avConsent
	if currentConsent != nil {
		c := *currentConsent
		consent = &c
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
		if consent != nil {
			p, e = securePreviewRawWithConsent(ctx, archive, name, root, approved, *consent, notify)
		} else {
			p, e = securePreviewRaw(ctx, archive, name, root, approved, notify)
		}
		if e == nil && !peHeadMZ(p) {
			e = errors.New(tr("Файл не является PE-исполняемым (нет сигнатуры MZ)"))
		}
		if e != nil {
			cleanupPreviewRoot(root)
		}
		mu.Lock()
		statusUpdates = append(statusUpdates, uiUpdate{done: true, err: e, path: p, peView: true})
		mu.Unlock()
		post.Call(mainWindow, wmUpdate, 0, 0)
	}()
}

// doRunExeFromArchive extracts the whole archive and launches the selected EXE.
func doRunExeFromArchive(name string) {
	if busy {
		return
	}
	if !securityActionAllowed(tr("Извлечь всё и запустить EXE")) {
		return
	}
	if strings.TrimSpace(name) == "" {
		return
	}
	remaining := previewRoots[:0]
	for _, r := range previewRoots {
		if e := os.RemoveAll(r); e == nil {
			continue
		}
		remaining = append(remaining, r)
	}
	previewRoots = remaining
	root, e := os.MkdirTemp("", "fawusk-run-*")
	if e != nil {
		message(tr("Запуск EXE"), e.Error(), 0x10)
		return
	}
	previewRoots = append(previewRoots, root)
	var consent *avConsent
	if currentConsent != nil {
		c := *currentConsent
		consent = &c
	}
	archive := currentPath
	password := activeArchivePassword
	dest := filepath.Join(root, "content")
	ctx, cancel := context.WithCancel(context.Background())
	cancelWork = cancel
	taskKind = "runexe"
	ctx = startUIWork(ctx, "prepare")
	if password != "" {
		ctx = withFAW4Options(ctx, faw4Options{Password: password})
	}
	setBusy(true)
	status(tr("Распаковка архива перед запуском EXE…"))
	go func() {
		var res avResult
		var e error
		if consent != nil {
			res, e = secureUnpackWithConsent(ctx, archive, dest, *consent, notify)
		} else {
			res, e = secureUnpack(ctx, archive, dest, notify)
		}
		exe := filepath.Join(dest, filepath.FromSlash(name))
		if e == nil {
			st, se := os.Lstat(exe)
			if se != nil || !st.Mode().IsRegular() {
				e = errors.New(tr("EXE не найден после распаковки"))
			}
		}
		upd := uiUpdate{done: true, err: e, path: exe, runExe: e == nil}
		if e == nil {
			upd.av = &res
		} else {
			cleanupPreviewRoot(root)
		}
		mu.Lock()
		statusUpdates = append(statusUpdates, upd)
		mu.Unlock()
		post.Call(mainWindow, wmUpdate, 0, 0)
	}()
}

func pePlainAction(name string) {
	switch askExeAction(false) {
	case exeChoiceView:
		showPEViewerFile(name)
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
