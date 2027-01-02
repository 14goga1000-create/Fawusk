package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var comdlg = syscall.NewLazyDLL("comdlg32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var ole = syscall.NewLazyDLL("ole32.dll")
var common = syscall.NewLazyDLL("comctl32.dll")

func proc(d *syscall.LazyDLL, n string) *syscall.LazyProc { return d.NewProc(n) }

var createWindow = proc(user, "CreateWindowExW")
var send = proc(user, "SendMessageW")
var post = proc(user, "PostMessageW")
var defWindow = proc(user, "DefWindowProcW")
var setText = proc(user, "SetWindowTextW")
var enable = proc(user, "EnableWindow")
var getText = proc(user, "GetWindowTextW")
var getLen = proc(user, "GetWindowTextLengthW")
var mainWindow uintptr
var controls = map[int]uintptr{}
var busy bool
var cancelWork context.CancelFunc
var font, headingFont, smallFont, buttonFont uintptr
var scale = 1.0
var instance uintptr
var bg, white uintptr
var resultPath string
var previewRoots []string
var mu sync.Mutex
var statusUpdates []uiUpdate
var pendingProgress *uiUpdate

type uiUpdate struct {
	percent      int
	text         string
	done         bool
	err          error
	path         string
	scan         bool
	folder       bool
	preview      bool
	peView       bool
	runExe       bool
	entries      []archiveEntry
	av           *avResult
	packPrepared *packReview
}
type point struct{ X, Y int32 }
type msg struct {
	Hwnd           uintptr
	Message        uint32
	Wparam, Lparam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}
type rect struct{ Left, Top, Right, Bottom int32 }
type wc struct {
	Size, Style                        uint32
	WndProc                            uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Class                        *uint16
	IconSmall                          uintptr
}
type openFilename struct {
	Size                      uint32
	Owner, Instance           uintptr
	Filter, CustomFilter      *uint16
	MaxCustom, FilterIndex    uint32
	File                      *uint16
	MaxFile                   uint32
	FileTitle                 *uint16
	MaxFileTitle              uint32
	InitialDir, Title         *uint16
	Flags                     uint32
	FileOffset, FileExtension uint16
	DefExt                    *uint16
	CustData, Hook            uintptr
	Template                  *uint16
	Reserved                  uintptr
	Reserved2, FlagsEx        uint32
}
type browseInfo struct {
	Owner, Root      uintptr
	Display, Title   *uint16
	Flags            uint32
	Callback, Lparam uintptr
	Image            int32
}

const (
	idFiles        = 101
	idAdd          = 102
	idFolder       = 103
	idRemove       = 104
	idClear        = 105
	idFormat       = 106
	idLevel        = 107
	idOutput       = 108
	idBrowse       = 109
	idPack         = 110
	idUnpack       = 111
	idCancel       = 112
	idProgress     = 113
	idStatus       = 114
	idOpen         = 115
	idTitle        = 116
	idSubtitle     = 117
	idFileLabel    = 118
	idFormatLabel  = 119
	idLevelLabel   = 120
	idOutputLabel  = 121
	idNote         = 122
	wmUpdate       = 0x8001
	wmLanguage     = 0x8003
	wmDeferredInit = 0x8007
	wmWhatsNew     = 0x8008
	wmWeakOffer    = 0x8009
)

func u(s string) *uint16    { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr(p *uint16) uintptr { return uintptr(unsafe.Pointer(p)) }
func scaled(n int) int32    { return int32(float64(n) * scale) }
func notify(n int, text string) {
	mu.Lock()
	pendingProgress = &uiUpdate{percent: n, text: text}
	mu.Unlock()
	post.Call(mainWindow, wmUpdate, 0, 0)
}
func notifyDone(e error, path string) {
	mu.Lock()
	statusUpdates = append(statusUpdates, uiUpdate{done: true, err: e, path: path})
	mu.Unlock()
	post.Call(mainWindow, wmUpdate, 0, 0)
}
func text(h uintptr) string {
	n, _, _ := getLen.Call(h)
	b := make([]uint16, n+1)
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), n+1)
	return syscall.UTF16ToString(b)
}
func status(s string) { setText.Call(controls[idStatus], ptr(u(s))) }
func messageBox(owner uintptr, title, body string, flags uintptr) uintptr {
	end := beginNativeModal()
	defer end()
	r, _, _ := proc(user, "MessageBoxW").Call(owner, ptr(u(body)), ptr(u(title)), flags)
	return r
}
func message(title, body string, flags uintptr) uintptr {
	return messageBox(mainWindow, title, body, flags)
}
func control(id int, class, caption string, style uintptr) uintptr {
	h, _, _ := createWindow.Call(0, ptr(u(class)), ptr(u(caption)), 0x40000000|0x10000000|style, 0, 0, 0, 0, mainWindow, uintptr(id), instance, 0)
	controls[id] = h
	send.Call(h, 0x30, font, 1)
	return h
}
func label(id int, s string) uintptr  { return control(id, "STATIC", s, 0) }
func button(id int, s string) uintptr { return control(id, "BUTTON", s, 0x10000|0x0B) } // BS_OWNERDRAW

const (
	idMore      = 123
	idEmpty     = 124
	idEmptyHint = 125
	idPath      = 126
	idUp        = 127
	idExternal  = 128
	idLogo      = 133
)

var currentPath, currentKind, archivePrefix string
var entries []archiveEntry
var rows []archiveEntry
var taskKind string
var archiveReady bool
var pathOldProc uintptr

func programPath() string { p, _ := os.Executable(); return p }
func newWindow(p string) {
	args := []string{}
	if p != "" {
		args = append(args, p)
	}
	cmd := exec.Command(programPath(), args...)
	cmd.Env = childEnvWithoutSecrets()
	if e := cmd.Start(); e != nil {
		message(tr("Новое окно"), e.Error(), 0x10)
	} else {
		go cmd.Wait()
	}
}
func move(id, x, y, w, h int) {
	if controls[id] == 0 {
		return
	}
	proc(user, "MoveWindow").Call(controls[id], uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)), 1)
}
func show(id int, b bool) {
	if controls[id] == 0 {
		return
	}
	n := uintptr(0)
	if b {
		n = 5
	}
	proc(user, "ShowWindow").Call(controls[id], n)
}
func boolParam(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}
func layout() {
	var r rect
	proc(user, "GetClientRect").Call(mainWindow, uintptr(unsafe.Pointer(&r)))
	w := int(float64(r.Right) / scale)
	h := int(float64(r.Bottom) / scale)
	if w < 620 || h < 450 {
		return
	}
	m := 28
	full := w - 2*m
	move(idLogo, m, 23, 42, 42)
	move(idTitle, m+54, 20, full-280-54, 42)
	move(idLanguage, w-m-260, 28, 80, 130)
	move(idSubtitle, w-m-162, 30, 162, 28)
	move(idFileLabel, m, 87, full-222, 26)
	move(idAdd, w-m-196, 78, 138, 40)
	move(idMore, w-m-46, 78, 46, 40)
	move(idPath, m, 133, full-92, 34)
	move(idUp, w-m-80, 131, 80, 38)
	riskShown := currentKind == "archive" && currentAV != nil && currentAV.overridePossible() && (!currentAV.permitted() || currentAV.ReviewSignal > 0)
	if riskShown {
		riskWidth := 116
		if currentSettings().Language == "EN" {
			riskWidth = 142
		}
		move(idSecurity, m+bannerIconCol, 185, full-riskWidth-122-bannerIconCol, 48)
		move(idSecurityReport, w-m-riskWidth-114, 189, 106, 40)
		move(idRisk, w-m-riskWidth, 189, riskWidth, 40)
	} else {
		move(idSecurity, m+bannerIconCol, 185, full-136-bannerIconCol, 48)
		move(idSecurityReport, w-m-128, 189, 128, 40)
	}
	move(idFiles, m, 245, full, h-415)
	resizeTable(full)
	move(idEmpty, m, 285, full, 38)
	move(idEmptyHint, m, 328, full, 44)
	y := h - 128
	move(idFormatLabel, m, y-30, 250, 22)
	move(idLevelLabel, m+262, y-30, 155, 22)
	move(idFormat, m, y, 250, 180)
	move(idLevel, m+262, y, 155, 180)
	move(idPack, w-m-148, y-8, 148, 44)
	move(idUnpack, w-m-148, y-8, 148, 44)
	move(idCancel, w-m-148, y-8, 148, 44)
	move(idProgress, m, h-73, full, 8)
	move(idStatus, m, h-52, full, 38)
}

type archiveFormatChoice struct {
	code string
	key  string
}

var archiveFormatChoices = []archiveFormatChoice{
	{"faw5", "FAW 5 · дедупликация"},
	{"faw4", "FAW 4 · Авто (макс.)"},
	{"faw4-zstd", "FAW 4 · Zstd (быстро)"},
	{"faw4-lzma2", "FAW 4 · LZMA2 (максимум)"},
	{"faw3", "FAW 3 · рекомендуемый"},
	{"faw2", "FAW 2 · классический"},
	{"faw1", "FAW 1 · совместимость"},
	{"zip", "ZIP · совместимый"},
}

func archiveFormatLabels() []string {
	labels := make([]string, len(archiveFormatChoices))
	for i, c := range archiveFormatChoices {
		labels[i] = tr(c.key)
	}
	return labels
}

func chooseFormat() string {
	r, _, _ := send.Call(controls[idFormat], 0x147, 0, 0)
	if r >= uintptr(len(archiveFormatChoices)) {
		return archiveFormatChoices[0].code
	}
	return archiveFormatChoices[r].code
}
func outputExt() string {
	if chooseFormat() == "zip" {
		return "zip"
	}
	return "faw"
}
func selected() int { return selectedTableRow() }
func refresh() {
	refreshTable()
	display := currentPath
	if archivePrefix != "" {
		display += "  ›  " + strings.TrimSuffix(archivePrefix, "/")
	}
	setText.Call(controls[idPath], ptr(u(display)))
	caption := tr("Один файл или папка на окно")
	switch currentKind {
	case "dir":
		t := totals(rows)
		caption = tr("Папка · ") + countText(t.Files, tr("файл"), tr("файла"), tr("файлов")) + " · " + countText(t.Directories, tr("папка"), tr("папки"), tr("папок"))
	case "file":
		caption = tr("Обычный файл")
	case "archive":
		t := totals(rows)
		caption = tr("Архив · ") + countText(t.Files, tr("файл"), tr("файла"), tr("файлов")) + " · " + countText(t.Directories, tr("папка"), tr("папки"), tr("папок"))
	}
	setText.Call(controls[idFileLabel], ptr(u(caption)))
	hasList := currentKind == "dir" || currentKind == "archive"
	show(idFiles, hasList)
	show(idEmpty, currentKind == "")
	show(idEmptyHint, currentKind == "")
	if currentKind == "" {
		setText.Call(controls[idEmpty], ptr(u(tr("Откройте файл или папку"))))
		setText.Call(controls[idEmptyHint], ptr(u(tr("или перетащите один путь в окно"))))
	} else if hasList {
		title, hint := tr("Папка пуста"), tr("Можно упаковать пустую папку")
		if currentKind == "archive" {
			title, hint = tr("Архив не прочитан"), tr("Откройте архив для проверки")
			if busy {
				title, hint = tr("Чтение архива…"), tr("Содержимое появится после проверки")
			} else if archiveReady {
				title, hint = tr("Нет элементов"), tr("В этой папке архива нет файлов")
			}
		}
		setText.Call(controls[idEmpty], ptr(u(title)))
		setText.Call(controls[idEmptyHint], ptr(u(hint)))
	}
	show(idPack, !busy && currentKind != "archive")
	show(idFormat, currentKind != "archive")
	show(idLevel, currentKind != "archive")
	show(idFormatLabel, currentKind != "archive")
	show(idLevelLabel, currentKind != "archive")
	show(idUnpack, !busy && currentKind == "archive")
	enable.Call(controls[idFormat], boolParam(!busy && (currentKind == "dir" || currentKind == "file")))
	enable.Call(controls[idLevel], boolParam(!busy && (currentKind == "dir" || currentKind == "file")))
	enable.Call(controls[idPack], boolParam(!busy && (currentKind == "dir" || currentKind == "file")))
	enable.Call(controls[idUnpack], boolParam(!busy && currentKind == "archive" && archiveReady && uiActionPermitted()))
	refreshSecurity()
	enable.Call(controls[idUp], boolParam(!busy && (currentKind == "dir" || currentKind == "archive")))
}
func setBusy(b bool) {
	busy = b
	for _, id := range []int{idAdd, idMore, idFormat, idLevel, idFiles, idUp, idPath, idSecurityReport, idRisk, idLanguage} {
		enable.Call(controls[id], boolParam(!b))
	}
	show(idUnpack, !b)
	show(idCancel, b)
	enable.Call(controls[idCancel], boolParam(b))
	show(idProgress, b)
	refresh()
}
func notifyScan(e error, a []archiveEntry, av avResult) {
	mu.Lock()
	statusUpdates = append(statusUpdates, uiUpdate{done: true, err: e, scan: true, entries: a, av: &av})
	mu.Unlock()
	post.Call(mainWindow, wmUpdate, 0, 0)
}
func openPath(p string) {
	if busy || p == "" {
		return
	}
	absolute, e := filepath.Abs(p)
	if e != nil {
		message(tr("Путь"), e.Error(), 0x10)
		return
	}
	info, e := os.Lstat(absolute)
	if e != nil {
		message(tr("Открытие"), e.Error(), 0x10)
		return
	}
	if isLink(info) || platformUnsafe(absolute, info) {
		message(tr("Открытие"), tr("Ссылки, junction и специальные файлы пока не поддерживаются"), 0x40)
		return
	}
	currentAV = nil
	currentConsent = nil
	avPhase = ""
	currentPath = absolute
	archivePrefix = ""
	activeArchivePassword = ""
	entries = nil
	archiveReady = false
	rows = nil
	resultPath = ""
	if info.IsDir() {
		currentKind = "dir"

		ctx, cancel := context.WithCancel(context.Background())
		cancelWork = cancel
		taskKind = "folder"
		ctx = startUIWork(ctx, "prepare")
		setBusy(true)
		status(tr("Чтение папки…"))
		go func() {
			a, e := readFolder(ctx, absolute, notify)
			mu.Lock()
			statusUpdates = append(statusUpdates, uiUpdate{done: true, err: e, scan: true, folder: true, entries: a})
			mu.Unlock()
			post.Call(mainWindow, wmUpdate, 0, 0)
		}()
		return
	}
	version, e := archiveVersion(absolute)
	if e != nil {
		currentKind = "archive"
		failed := newRuntimeAV(context.Background(), nil)
		failed.incomplete("ARCHIVE_READ_ERROR", "[archive]", e.Error())
		r := failed.finish()
		currentAV = &r
		refresh()
		message(tr("Чтение архива"), e.Error(), 0x10)
		return
	}
	if version != 0 {
		archivePass := ""
		if archiveNeedsPassword(absolute) {
			if pendingOpenPassword != "" {
				archivePass = pendingOpenPassword
				pendingOpenPassword = ""
			} else {
				pw, ok := askArchivePassword()
				if !ok {
					return
				}
				archivePass = pw
			}
		}
		activeArchivePassword = archivePass
		currentKind = "archive"
		avPhase = tr("Проверка архива CustomAV…")
		refresh()
		taskKind = "scan"
		ctx, cancel := context.WithCancel(context.Background())
		ctx = startUIWork(ctx, "prepare")
		if archivePass != "" {
			ctx = withFAW4Options(ctx, faw4Options{Password: archivePass})
		}
		cancelWork = cancel
		setBusy(true)
		status(tr("Чтение и проверка архива…"))
		go func() {
			a, e := scanArchive(ctx, absolute, notify)
			if e != nil {
				r := newRuntimeAV(ctx, notify)
				r.incomplete("ARCHIVE_CATALOGUE_ERROR", "[archive]", e.Error())
				notifyScan(e, a, r.finish())
				return
			}
			r := scanSecurity(ctx, absolute, notify)
			notifyScan(nil, a, r)
		}()
		return
	}
	currentKind = "file"
	refresh()
	status(tr("Двойной клик по пути — открыть файл внешним приложением"))
}
func activateRow() {
	if busy {
		return
	}
	i := selected()
	if i < 0 || i >= len(rows) {
		return
	}
	a := rows[i]
	if currentKind == "archive" {
		if a.Directory {
			archivePrefix = a.Name + "/"
			rows = archiveChildren(entries, archivePrefix)
			if sortColumn != 0 || sortDescending {
				orderRows(rows, sortColumn, sortDescending)
			}
			refresh()
			status(tr("Двойной клик — просмотр медиа и документов"))
		} else if isPEFileName(a.Name) {
			peArchiveAction(a.Name)
		} else {
			doPreview(a.Name)
		}
		return
	}
	if a.Directory {
		openPath(a.Name)
		return
	}
	info, e := os.Lstat(a.Name)
	if e != nil {
		message(tr("Открытие"), e.Error(), 0x10)
		return
	}
	if isLink(info) || platformUnsafe(a.Name, info) {
		message(tr("Открытие"), tr("Ссылки и специальные файлы пока не поддерживаются"), 0x40)
		return
	}
	version, e := archiveVersion(a.Name)
	if e != nil || version != 0 {
		openPath(a.Name)
	} else if isPEFileName(a.Name) {
		pePlainAction(a.Name)
	} else {
		openExternal(a.Name)
	}
}
func goUp() {
	if busy {
		return
	}
	if currentKind == "dir" {
		openPath(filepath.Dir(currentPath))
	}
	if currentKind == "archive" {
		if archivePrefix == "" {
			openPath(filepath.Dir(currentPath))
			return
		}
		p := path.Dir(strings.TrimSuffix(archivePrefix, "/"))
		archivePrefix = ""
		if p != "." {
			archivePrefix = p + "/"
		}
		rows = archiveChildren(entries, archivePrefix)
		if sortColumn != 0 || sortDescending {
			orderRows(rows, sortColumn, sortDescending)
		}
		refresh()
	}
}
func openExternal(p string) {
	if p == "" {
		return
	}
	r, _, _ := proc(shell, "ShellExecuteW").Call(mainWindow, ptr(u("open")), ptr(u(p)), 0, 0, 1)
	if r <= 32 {
		message(tr("Открытие файла"), tr("Windows не смогла открыть файл. Проверьте назначенное приложение и путь."), 0x10)
	}
}
func openResult() {
	if resultPath == "" {
		return
	}
	p := resultPath
	if st, e := os.Stat(p); e == nil && !st.IsDir() {
		p = filepath.Dir(p)
	}
	openExternal(p)
}
func defaultOutputFor(inputs []string) string {
	return packOutputName(inputs, currentPath, outputExt())
}
func doPack() {
	if busy || (currentKind != "dir" && currentKind != "file") {
		return
	}
	selected := selectedTableRows()
	inputs := packInputs(currentPath, currentKind, rows, selected)
	if len(inputs) == 0 {
		return
	}
	format, ext := chooseFormat(), outputExt()
	baseFormat, codecSel := faw4FormatToken(format)
	p := fileDialog(true, false, tr("Архив ")+strings.ToUpper(ext)+"|*."+ext+"||", tr("Создать архив"), defaultOutputFor(inputs), ext)
	if len(p) == 0 {
		return
	}
	out, e := filepath.Abs(p[0])
	if e != nil {
		message(tr("Путь"), e.Error(), 0x10)
		return
	}
	var f4 faw4Options
	if baseFormat == "faw5" || baseFormat == "faw4" {
		pw, rec, vol, ok := faw4OptionsDialog()
		if !ok {
			return
		}
		f4 = faw4Options{Codec: codecSel, RecoveryPercent: rec, VolumeSize: int64(vol) << 20, Password: pw}
	}
	n, _, _ := send.Call(controls[idLevel], 0x147, 0, 0)
	level := []int{1, 6, 9}[min(n, 2)]
	ctx, cancel := context.WithCancel(context.Background())
	cancelWork = cancel
	taskKind = "preparepack"
	setBusy(true)
	ctx = startUIWork(ctx, "prepare")
	status(tr("Подготовка сводки упаковки…"))
	selectedInput := len(selected) > 0 && currentKind == "dir"
	go func() {
		r, e := preparePackReview(ctx, inputs, out, baseFormat, level, selectedInput)
		if e == nil && r != nil {
			r.F4 = f4
		}
		mu.Lock()
		statusUpdates = append(statusUpdates, uiUpdate{done: true, err: e, packPrepared: r})
		mu.Unlock()
		post.Call(mainWindow, wmUpdate, 0, 0)
	}()
}
func launchReviewedPack(r *packReview) {
	accepted, scan := confirmPackReview(r)
	if !accepted {
		status(tr("Упаковка отменена"))
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancelWork = cancel
	taskKind = "pack"
	setBusy(true)
	ctx = startUIWork(ctx, "prepare")
	if r.Format == "faw4" || r.Format == "faw5" {
		ctx = withFAW4Options(ctx, r.F4)
	}
	send.Call(controls[idProgress], 0x402, 0, 0)
	status(tr("Подготовка…"))
	go func() {
		av, e := packWithScanChoice(ctx, r.Inputs, r.Output, r.Format, r.Level, scan, notify)
		mu.Lock()
		statusUpdates = append(statusUpdates, uiUpdate{done: true, err: e, path: r.Output, av: av})
		mu.Unlock()
		post.Call(mainWindow, wmUpdate, 0, 0)
	}()
}
func doUnpack() { doUnpackChoice(false) }

func windowsUnpackFolderName(archivePath string) string {
	return cliDefaultUnpackName(filepath.Base(archivePath)) + "-unpacked"
}

func doUnpackChoice(onlySelected bool) {
	if busy || currentKind != "archive" {
		return
	}
	if !securityActionAllowed(tr("Распаковка")) {
		return
	}
	var choices []extractionChoice
	if onlySelected {
		for _, i := range selectedTableRows() {
			if i >= 0 && i < len(rows) {
				a := rows[i]
				choices = append(choices, extractionChoice{a.Name, a.Directory})
			}
		}
		if len(choices) == 0 {
			message(tr("Распаковка"), tr("Выберите файлы или папки для распаковки"), 0x40)
			return
		}
	}
	parent := folderDialogAt(tr("Где создать новую папку с результатом распаковки?"), filepath.Dir(currentPath))
	if parent == "" {
		return
	}
	base := windowsUnpackFolderName(currentPath)
	dest := filepath.Join(parent, base)
	for n := 2; ; n++ {
		_, e := os.Lstat(dest)
		if os.IsNotExist(e) {
			break
		}
		if e != nil {
			message(tr("Ошибка"), e.Error(), 0x10)
			return
		}
		if n > 9999 {
			message(tr("Ошибка"), tr("Не найдено свободное имя папки"), 0x10)
			return
		}
		dest = filepath.Join(parent, fmt.Sprintf("%s-%d", base, n))
	}
	input := currentPath
	consent := currentConsent
	var unpackPass string
	if archiveNeedsPassword(input) {
		pw, ok := askArchivePassword()
		if !ok {
			return
		}
		unpackPass = pw
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancelWork = cancel
	taskKind = "unpack"
	setBusy(true)
	ctx = startUIWork(ctx, "prepare")
	if unpackPass != "" {
		ctx = withFAW4Options(ctx, faw4Options{Password: unpackPass})
	}
	status(tr("Распаковка…"))
	go func() {
		var r avResult
		var e error
		if onlySelected {
			r, e = secureUnpackSelected(ctx, input, dest, choices, consent, notify)
		} else if consent != nil {
			r, e = secureUnpackWithConsent(ctx, input, dest, *consent, notify)
		} else {
			r, e = secureUnpack(ctx, input, dest, notify)
		}
		mu.Lock()
		statusUpdates = append(statusUpdates, uiUpdate{done: true, err: e, path: dest, av: &r})
		mu.Unlock()
		post.Call(mainWindow, wmUpdate, 0, 0)
	}()
}
func popup(id int, opening bool) {
	if busy {
		return
	}
	menu, _, _ := proc(user, "CreatePopupMenu").Call()
	defer proc(user, "DestroyMenu").Call(menu)
	addItem := func(m, flags, number uintptr, s string) { proc(user, "AppendMenuW").Call(m, flags, number, ptr(u(s))) }
	if opening {
		addItem(menu, 0, 1001, tr("Файл или архив…"))
		addItem(menu, 0, 1002, tr("Папку…"))
	} else {
		addItem(menu, 0, 1003, tr("Новое окно"))
		f := uintptr(0)
		if resultPath == "" {
			f = 3
		}
		addItem(menu, f, 1008, tr("Папка результата"))
		addItem(menu, 0, 1011, tr("Добавить .faw в «Открыть с помощью»"))
		flags := uintptr(3)
		if currentKind == "archive" && currentAV != nil {
			flags = 0
		}
		addItem(menu, flags, 1012, tr("Отчёт CustomAV…"))
		addItem(menu, flags, 1013, tr("Сохранить отчёт CustomAV (JSON)…"))
		addItem(menu, flags, 1015, tr("Сохранить зашифрованный отчёт CustomAV…"))
		addItem(menu, 0, 1016, tr("Открыть зашифрованный отчёт…"))
		addItem(menu, 0, 1017, tr("Менеджер архивов…"))
		addItem(menu, 0, 1014, tr("Настройки…"))
		addItem(menu, 0, 1009, tr("О Fawusk"))
	}
	var r rect
	proc(user, "GetWindowRect").Call(controls[id], uintptr(unsafe.Pointer(&r)))
	action, _, _ := proc(user, "TrackPopupMenu").Call(menu, 0x102, uintptr(r.Left), uintptr(r.Bottom), 0, mainWindow, 0)
	switch action {
	case 1001:
		p := fileDialog(false, false, tr("Все файлы|*.*|Архивы (FAW, ZIP, RAR, 7z, ISO, TAR, GZ, BZ2, XZ, ZST)|*.faw;*.zip;*.rar;*.7z;*.iso;*.tar;*.gz;*.tgz;*.bz2;*.tbz2;*.xz;*.txz;*.zst;*.tzst||"), tr("Открыть файл или архив"), "", "")
		if len(p) > 0 {
			openPath(p[0])
		}
	case 1002:
		if p := folderDialog(tr("Открыть папку")); p != "" {
			openPath(p)
		}
	case 1003:
		newWindow("")
	case 1008:
		openResult()
	case 1011:
		if e := registerFAWOpenWith(); e != nil {
			message(tr("Регистрация FAW"), e.Error(), 0x10)
		} else {
			message(tr("Регистрация FAW"), tr("Fawusk добавлен в список «Открыть с помощью» для .faw.\n\nПриложение по умолчанию не менялось. Выберите Fawusk средствами Windows. Не перемещайте EXE после регистрации."), 0x40)
		}
	case 1012:
		showAVReport()
	case 1013:
		saveAVReport()
	case 1015:
		saveEncryptedAVReport()
	case 1016:
		openEncryptedAVReport()
	case 1017:
		showArchiveManager()
	case 1014:
		showSettings()
	case 1009:
		message("Fawusk "+appVersion, "Fawusk "+appVersion+tr("\n\nАрхиватор для Windows и Linux на собственном Engine 4.5.0.\nFAW 5: контентные блоки с дедупликацией, FE1/Zstd/Store и AES-256-GCM.\nFAW 5: восстановление записей, многотомные архивы .faw.001… и редактор в браузере.\nBeta 6: встроенное обновление с загрузкой установщика и лёгкий консольный CLI (FAW 5 и ZIP, быстрый режим).\nBeta 7: лёгкий консольный CLI стал компактнее, движок ускорен, исправлены установщик и окно настроек.\nBeta 7.1: исправлены уведомление об обновлении поверх других окон, безопасность и обработка ошибок в лёгком CLI, баги движка.\n1.6: финальная бета — Engine 4.5.0 и формат FAW 5 v5 заморожены, финальные багфиксы и подготовка к RC/v1.\nBeta 9: MegaPatch I — исправлены папки FAW 5 на Linux, RAR-даты UTC, golden-фикстуры, обязательный CI, исходники в cmd/fawusk и добавлен RPM для Red OS.\nBeta 8.1: окно обновления подбирает размер по содержимому — кнопки всегда видны; установщик ставит версионированный exe, поэтому Task Manager показывает актуальное имя процесса.\nBeta 8: ускорен запуск, добавлено окно «Что нового», просмотр EXE как папки, исправлены окно обновления и разворот на весь экран.\nFAW 4 v1: Zstd/LZMA2/автовыбор, AES-256-GCM, восстановление 1–5% и многотомные архивы.\nСоздание: FAW 1–5 и ZIP.\nЧтение: FAW 1–5, ZIP, RAR, 7z, ISO, TAR, GZ, BZ2, XZ и ZST.\n\nМенеджер архивов: названия, пароли в памяти и действия в меню «⋮».\nЛимиты распаковки защищают от бомб и слишком глубоких архивов.\nCustomAV показывает правило, доказательства и фрагмент находки.\nФормат FAW 4 совместим с Beta 1/1.1. Внешние архиваторы и облачные сервисы не требуются.\nCustomAV выполняет ограниченный статический анализ и не заменяет полноценный антивирус.\nBeta-версия: храните резервные копии важных данных."), 0x40)
	}
}
func pathProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	if msg == 0x203 && currentKind == "file" && !busy {
		post.Call(mainWindow, 0x111, idExternal, 0)
		return 0
	}
	r, _, _ := proc(user, "CallWindowProcW").Call(pathOldProc, hwnd, uintptr(msg), wparam, lparam)
	return r
}

var (
	modalIsWindow        = func(h uintptr) bool { r, _, _ := proc(user, "IsWindow").Call(h); return r != 0 }
	modalDestroyWindow   = func(h uintptr) { proc(user, "DestroyWindow").Call(h) }
	modalPostQuitMessage = func(code uintptr) { proc(user, "PostQuitMessage").Call(code) }
)

const maxDroppedFiles = 256

func clampDroppedFileCount(raw uintptr) int {
	if raw == 0 || raw == 0xFFFFFFFF || raw == ^uintptr(0) {
		return 0
	}
	if raw > maxDroppedFiles {
		return maxDroppedFiles
	}
	return int(raw)
}

// finishModalLoop cleans up a nested modal message loop when GetMessageW
// returns <= 0. WM_QUIT (r == 0) is re-posted so the main loop exits too.
func finishModalLoop(r int32, exitCode, hwnd uintptr) {
	if r > 0 {
		return
	}
	if hwnd != 0 && modalIsWindow(hwnd) {
		modalDestroyWindow(hwnd)
	}
	if r == 0 {
		modalPostQuitMessage(exitCode)
	}
}

var nativeModalDepth atomic.Int32

func beginNativeModal() func() {
	nativeModalDepth.Add(1)
	var once sync.Once
	return func() {
		once.Do(func() {
			if nativeModalDepth.Add(-1) == 0 {
				resumePendingUpdates()
			}
		})
	}
}

// resumePendingUpdates re-posts wmUpdate after a modal window closes so
// updates deferred by wmUpdate are not lost.
func resumePendingUpdates() {
	if mainWindow == 0 || modalWindowOpen() {
		return
	}
	mu.Lock()
	has := pendingProgress != nil || len(statusUpdates) > 0
	mu.Unlock()
	pendingUpdateMu.Lock()
	hasUpdate := hasPending
	updPendingMu.Lock()
	hasInstall := updPendingOK
	updPendingMu.Unlock()
	deferredUiMu.Lock()
	whatsNew := deferredWhatsNew
	weakOffer := deferredWeakOffer
	deferredWhatsNew = false
	deferredWeakOffer = false
	deferredUiMu.Unlock()
	pendingUpdateMu.Unlock()
	if has {
		modalPostMessage(wmUpdate)
	}
	if hasUpdate {
		modalPostMessage(wmUpdateCheck)
	}
	if hasInstall {
		modalPostMessage(wmStartUpdateInstall)
	}
	if whatsNew {
		modalPostMessage(wmWhatsNew)
	}
	if weakOffer {
		modalPostMessage(wmWeakOffer)
	}
}

var (
	deferredUiMu      sync.Mutex
	deferredWhatsNew  bool
	deferredWeakOffer bool
	modalPostMessage  = func(msg uint32) { post.Call(mainWindow, uintptr(msg), 0, 0) }
)

func modalWindowOpen() bool {
	if nativeModalDepth.Load() > 0 {
		return true
	}
	for _, h := range []uintptr{f4Hwnd, cfgWindow, managerHwnd, updWindow, packReviewWindow, updInstHwnd, peChoiceHwnd, wsnHwnd, encDialogWindow} {
		if h == 0 {
			continue
		}
		if modalIsWindow(h) {
			return true
		}
	}
	return false
}

func wndProc(hwnd uintptr, messageID uint32, wparam, lparam uintptr) uintptr {
	switch messageID {
	case wmUpdateCheck:
		if !modalWindowOpen() {
			handleStartupUpdatePrompt()
		}
		return 0
	case wmStartUpdateInstall:
		if !modalWindowOpen() {
			runQueuedWindowsUpdateInstall()
		}
		return 0
	case wmWhatsNew:
		if !modalWindowOpen() {
			showWhatsNewIfNeeded()
			return 0
		}
		deferredUiMu.Lock()
		deferredWhatsNew = true
		deferredUiMu.Unlock()
		return 0
	case wmWeakOffer:
		if !modalWindowOpen() {
			showWeakPCOfferIfNeeded()
			return 0
		}
		deferredUiMu.Lock()
		deferredWeakOffer = true
		deferredUiMu.Unlock()
		return 0
	case 0x4e:
		return tableNotification(lparam)
	case 0x2b:
		return drawItemProc(lparam)
	case 0xf:
		drawMainBackground(hwnd)
		return 0
	case 0x2c:
		var a measureItem
		kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&a)), lparam, unsafe.Sizeof(a))
		if int(a.ID) == idFiles {
			a.Height = uint32(scaled(34))
			kernel.NewProc("RtlMoveMemory").Call(lparam, uintptr(unsafe.Pointer(&a)), unsafe.Sizeof(a))
			return 1
		}
	case 1:
		mainWindow = hwnd
		applyWindowChrome(hwnd)
		font, _, _ = proc(gdi, "CreateFontW").Call(uintptr(-scaled(16)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, ptr(u("Segoe UI")))
		headingFont, _, _ = proc(gdi, "CreateFontW").Call(uintptr(-scaled(31)), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, ptr(u("Segoe UI")))
		smallFont, _, _ = proc(gdi, "CreateFontW").Call(uintptr(-scaled(14)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, ptr(u("Segoe UI")))
		buttonFont, _, _ = proc(gdi, "CreateFontW").Call(uintptr(-scaled(15)), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, ptr(u("Segoe UI")))
		white, _, _ = proc(gdi, "CreateSolidBrush").Call(0x00FFFFFF)
		control(idLogo, "STATIC", " ", 0x0D) // SS_OWNERDRAW: vector logo painted in drawLogo
		label(idTitle, "Fawusk")
		control(idLanguage, "COMBOBOX", "", 0x3|0x10000|0x00200000)
		for _, s := range []string{"RU", "EN"} {
			send.Call(controls[idLanguage], 0x143, 0, ptr(u(s)))
		}
		lang := 0
		if currentSettings().Language == "EN" {
			lang = 1
		}
		send.Call(controls[idLanguage], 0x14e, uintptr(lang), 0)
		send.Call(controls[idTitle], 0x30, headingFont, 1)
		control(idSubtitle, "STATIC", appVersion, 2)
		send.Call(controls[idSubtitle], 0x30, smallFont, 1)
		label(idFileLabel, tr("Один путь на окно"))
		button(idAdd, tr("Открыть…"))
		button(idMore, "…")
		control(idPath, "EDIT", "", 0x00800000|0x10000|0x80|0x800)
		pathOldProc, _, _ = proc(user, "SetWindowLongPtrW").Call(controls[idPath], ^uintptr(3), syscall.NewCallback(pathProc))
		button(idUp, tr("Вверх"))
		label(idSecurity, tr("CustomAV · проверка при открытии архива"))
		send.Call(controls[idSecurity], 0x30, smallFont, 1)
		button(idSecurityReport, tr("Отчёт…"))
		button(idRisk, tr("Всё равно"))
		control(idEmpty, "STATIC", tr("Откройте файл или папку"), 1)
		control(idEmptyHint, "STATIC", tr("или перетащите один путь в окно"), 1)
		label(idFormatLabel, tr("Формат архива"))
		label(idLevelLabel, tr("Сжатие"))
		send.Call(controls[idFormatLabel], 0x30, smallFont, 1)
		send.Call(controls[idLevelLabel], 0x30, smallFont, 1)
		control(idFormat, "COMBOBOX", "", 0x3|0x10000|0x00200000)
		for _, s := range archiveFormatLabels() {
			send.Call(controls[idFormat], 0x143, 0, ptr(u(s)))
		}
		send.Call(controls[idFormat], 0x14e, 0, 0)
		control(idLevel, "COMBOBOX", "", 0x3|0x10000|0x00200000)
		for _, s := range []string{tr("Быстрый"), tr("Хороший"), tr("Максимальный")} {
			send.Call(controls[idLevel], 0x143, 0, ptr(u(s)))
		}
		send.Call(controls[idLevel], 0x14e, 0, 0)
		control(idPack, "BUTTON", tr("Упаковать"), 0x10000|0x0B)
		button(idUnpack, tr("Распаковать…"))
		button(idCancel, tr("Отмена"))
		control(idProgress, "msctls_progress32", "", 1)
		send.Call(controls[idProgress], 0x406, 0, 100)
		send.Call(controls[idProgress], 0x409, 0, 0x00DE8327)  // PBM_SETBARCOLOR: accent blue
		send.Call(controls[idProgress], 0x2001, 0, 0x00F2EAE3) // PBM_SETBKCOLOR: light track
		label(idStatus, tr("Откройте один путь · дополнительные окна доступны в меню «…»"))
		send.Call(controls[idStatus], 0x30, smallFont, 1)
		proc(shell, "DragAcceptFiles").Call(hwnd, 1)
		post.Call(hwnd, wmDeferredInit, 0, 0)
		setBusy(false)
		return 0
	case wmDeferredInit:
		initTable()
		for _, id := range []int{idAdd, idMore, idUp, idSecurityReport, idRisk, idPack, idUnpack, idCancel} {
			if controls[id] != 0 {
				installButtonHover(controls[id])
			}
		}
		refresh()
		return 0
	case 5:
		layout()
		proc(user, "RedrawWindow").Call(hwnd, 0, 0, 0x0185)
		return 0
	case 0x24:
		minimum := point{scaled(700), scaled(670)}
		kernel.NewProc("RtlMoveMemory").Call(lparam+24, uintptr(unsafe.Pointer(&minimum)), unsafe.Sizeof(minimum))
		return 0
	case 0x113:
		if wparam == workTimer {
			displayUIWork()
			return 0
		}
	case 0x7b:
		if !busy && wparam == controls[idFiles] {
			fileContextMenu(lparam)
			return 0
		}
	case 0x111:
		id := int(wparam & 0xffff)
		code := int((wparam >> 16) & 0xffff)
		if busy && id != idCancel {
			return 0
		}
		switch id {
		case ctxPack, ctxExtract, ctxOpen, ctxProperties, ctxCopy:
			fileContextAction(id)
		case idLanguage:
			if code == 9 {
				post.Call(hwnd, wmLanguage, 0, 0)
			}
		case 1014:
			showSettings()
		case idAdd:
			popup(idAdd, true)
		case idMore:
			popup(idMore, false)
		case idUp:
			goUp()
		case idPack:
			doPack()
		case idUnpack:
			doUnpack()
		case idRisk:
			allowRisk()
		case idSecurityReport:
			showAVReport()
		case idExternal:
			if currentKind == "file" {
				openExternal(currentPath)
			}
		case idFiles:
			if code == 2 {
				activateRow()
			}
		case idCancel:
			if cancelWork != nil {
				cancelWork()
				enable.Call(controls[idCancel], 0)
				status(tr("Отмена и очистка…"))
			}
		}
		return 0
	case 0x233:
		if !busy && !modalWindowOpen() {
			raw, _, _ := proc(shell, "DragQueryFileW").Call(wparam, 0xffffffff, 0, 0)
			n := clampDroppedFileCount(raw)
			for i := 0; i < n; i++ {
				b := make([]uint16, 32768)
				copied, _, _ := proc(shell, "DragQueryFileW").Call(wparam, uintptr(i), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
				if copied == 0 || copied == 0xFFFFFFFF || copied >= uintptr(len(b)) {
					continue
				}
				p := syscall.UTF16ToString(b)
				if p == "" {
					continue
				}
				if i == 0 {
					openPath(p)
				} else {
					newWindow(p)
				}
			}
		}
		proc(shell, "DragFinish").Call(wparam)
		return 0
	case wmLanguage:
		if !busy {
			changeLanguage()
		}
		return 0
	case wmUpdate:
		if modalWindowOpen() {
			return 0
		}
		mu.Lock()
		p := pendingProgress
		pendingProgress = nil
		updates := statusUpdates
		statusUpdates = nil
		mu.Unlock()
		if p != nil {
			send.Call(controls[idProgress], 0x402, uintptr(p.percent), 0)
			s := p.text
			if taskKind == "scan" {
				s = strings.Replace(s, tr("Распаковка:"), tr("Чтение:"), 1)
			}
			mu.Lock()
			activeWorkText = s
			mu.Unlock()
			displayUIWork()
		}
		for _, v := range updates {
			if cancelWork != nil {
				cancelWork()
				cancelWork = nil
			}
			if v.preview && v.err != nil && currentAV != nil && strings.Contains(v.err.Error(), tr("Архив изменился")) {
				currentAV.Complete = false
				currentAV.ScanComplete = false
				currentAV.Verdict = "INCOMPLETE SCAN / MANUAL REVIEW"
				currentAV.Findings = append(currentAV.Findings, avFinding{Severity: "medium", Rule: "ARCHIVE_CHANGED", Path: "[archive]", Detail: v.err.Error(), Category: "review"})
			}
			if v.av != nil && currentKind == "archive" {
				currentAV = v.av
			}
			if v.scan && !v.folder {
				avPhase = ""
			}
			setBusy(false)
			proc(user, "KillTimer").Call(mainWindow, workTimer)
			if v.err != nil {
				if errors.Is(v.err, context.Canceled) {
					status(tr("Отменено"))
				} else {
					status(tr("Операция не завершена"))
					body := v.err.Error()
					if taskKind == "pack" && v.av != nil {
						body += "\n\n" + v.av.summary()
					}
					message(tr("Fawusk — ошибка"), body, 0x10)
				}
			} else if v.packPrepared != nil {
				launchReviewedPack(v.packPrepared)
			} else if v.folder {
				rows = v.entries
				if sortColumn != 0 || sortDescending {
					orderRows(rows, sortColumn, sortDescending)
				}
				refresh()
				status(tr("Известный размер файлов: ") + formatBytes(totals(rows).Bytes) + tr(" · Двойной клик — открыть"))
			} else if v.scan {
				archiveReady = true
				entries = v.entries
				rows = archiveChildren(entries, archivePrefix)
				if sortColumn != 0 || sortDescending {
					orderRows(rows, sortColumn, sortDescending)
				}
				refresh()
				if currentAV != nil && !uiActionPermitted() {
					status(tr("Список доступен · просмотр и распаковка заблокированы CustomAV"))
				} else {
					status(tr("Данные архива: ") + formatBytes(totals(entries).Bytes) + tr(" · Двойной клик — просмотр"))
				}
			} else if v.peView {
				if v.path != "" {
					openPath(v.path)
					status(tr("Структура EXE открыта как папка"))
				}
			} else if v.runExe {
				openExternal(v.path)
				status(tr("Запуск EXE из распакованного архива"))
			} else if v.preview {
				openExternal(v.path)
				status(tr("Открыт только выбранный файл · приложение Windows"))
			} else {
				resultPath = v.path
				if taskKind == "pack" && v.av == nil {
					status(tr("Архив создан без CustomAV · проверка при открытии остаётся включённой") + " · " + tr("Время: ") + durationText(time.Since(workTotalStarted)))
					continue
				}
				status(tr("Готово · папка результата доступна в меню «…»") + " · " + tr("Время: ") + durationText(time.Since(workTotalStarted)))
			}
		}
		return 0
	case 0x138:
		if lparam == controls[idSecurity] {
			return securityStatic(wparam)
		}
		proc(gdi, "SetBkMode").Call(wparam, 1)
		color := uintptr(0x00392C20)
		if lparam == controls[idSubtitle] || lparam == controls[idStatus] || lparam == controls[idEmptyHint] || lparam == controls[idFormatLabel] || lparam == controls[idLevelLabel] {
			color = 0x00000000 | 0x006A7683
		}
		proc(gdi, "SetTextColor").Call(wparam, color)
		return bg
	case 0x133:
		proc(gdi, "SetBkMode").Call(wparam, 1)
		proc(gdi, "SetTextColor").Call(wparam, 0x00392C20)
		if white != 0 {
			return white
		}
		return bg
	case 0x10:
		if busy {
			message(tr("Операция выполняется"), tr("Сначала отмените операцию и дождитесь завершения очистки"), 0x40)
			return 0
		}
		proc(user, "DestroyWindow").Call(hwnd)
		return 0
	case 2:
		shutdownPreviews()
		destroyIconBrushes()
		if tableImages != 0 {
			proc(common, "ImageList_Destroy").Call(tableImages)
		}
		for _, f := range []uintptr{font, headingFont, smallFont, buttonFont} {
			proc(gdi, "DeleteObject").Call(f)
		}
		if white != 0 {
			proc(gdi, "DeleteObject").Call(white)
		}
		proc(user, "PostQuitMessage").Call(0)
		return 0
	}
	r, _, _ := defWindow.Call(hwnd, uintptr(messageID), wparam, lparam)
	return r
}

func main() {
	if len(os.Args) > 1 && cliInvoked(os.Args[1:]) {
		cliPrepareConsole()
		_ = startSettings()
		os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
	}
	settingsError := startSettings()
	if len(os.Args) > 1 && os.Args[1] == "--scan-customav" {
		os.Exit(runAVCLI(os.Args[1:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "--decrypt-report" {
		os.Exit(runDecryptReportCLI(os.Args[1:]))
	}
	if len(os.Args) > 1 && os.Args[1] == "--cleanup-preview" {
		retryPreviewCleanup(os.Args[2:], 2*time.Minute)
		return
	}
	runtime.LockOSThread()
	go cleanupOrphanPreviews()
	ole.NewProc("CoInitializeEx").Call(0, 2)
	defer ole.NewProc("CoUninitialize").Call()
	if p := proc(user, "SetProcessDpiAwarenessContext"); p.Find() == nil {
		p.Call(^uintptr(1))
	} else {
		proc(user, "SetProcessDPIAware").Call()
	}
	if p := proc(user, "GetDpiForSystem"); p.Find() == nil {
		d, _, _ := p.Call()
		if d > 0 {
			scale = float64(d) / 96
		}
	}
	instance, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	init := struct{ Size, Classes uint32 }{8, 0x21}
	proc(common, "InitCommonControlsEx").Call(uintptr(unsafe.Pointer(&init)))
	bg, _, _ = proc(gdi, "CreateSolidBrush").Call(0x00F7F8F9)
	cursor, _, _ := proc(user, "LoadCursorW").Call(0, 32512)
	icon, _, _ := proc(user, "LoadIconW").Call(instance, 1)
	if icon == 0 {
		icon, _, _ = proc(user, "LoadIconW").Call(0, 32512)
	}
	cl := wc{Size: uint32(unsafe.Sizeof(wc{})), Style: 3, WndProc: syscall.NewCallback(wndProc), Instance: instance, Icon: icon, IconSmall: icon, Cursor: cursor, Background: bg, Class: u("FawuskMainWindow")}
	r, _, e := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl)))
	if r == 0 {
		message("Fawusk", fmt.Sprint(e), 0x10)
		return
	}
	mainWindow, _, e = createWindow.Call(0, ptr(cl.Class), ptr(u("Fawusk "+appVersion)), 0x00CF0000|0x02000000, 0x80000000, 0x80000000, uintptr(scaled(800)), uintptr(scaled(750)), 0, 0, instance, 0)
	if mainWindow == 0 {
		message("Fawusk", fmt.Sprint(e), 0x10)
		return
	}
	proc(user, "ShowWindow").Call(mainWindow, 1)
	proc(user, "UpdateWindow").Call(mainWindow)
	if settingsError != nil {
		message(tr("Настройки"), tr("Настройки повреждены или недоступны. Использованы значения по умолчанию.\n\n")+settingsError.Error(), 0x30)
	}
	post.Call(mainWindow, wmWhatsNew, 0, 0)
	post.Call(mainWindow, wmWeakOffer, 0, 0)
	if len(os.Args) > 1 {
		openPath(os.Args[1])
		for _, p := range os.Args[2:] {
			newWindow(p)
		}
	}
	go startupUpdateCheck()
	if os.Getenv("FAWUSK_UPDATE_PREVIEW") == "1" {
		queueWindowsUpdateInstall(updateInfo{Label: "1.6", URL: "https://github.com/14goga1000-create/Fawusk/releases/latest"})
	}
	var m msg
	for {
		r, _, _ := proc(user, "GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if m.Message == wmUpdateCheck {
			if !modalWindowOpen() {
				handleStartupUpdatePrompt()
			}
			continue
		}
		if m.Message == 0x100 && m.Wparam == 0x41 && m.Hwnd == controls[idFiles] && !busy {
			ctrl, _, _ := proc(user, "GetKeyState").Call(0x11)
			if int16(ctrl) < 0 {
				v := lvItem{State: 2, StateMask: 2}
				send.Call(controls[idFiles], 0x102b, ^uintptr(0), uintptr(unsafe.Pointer(&v)))
				continue
			}
		}
		if m.Message == 0x100 && m.Wparam == 0x0d && m.Hwnd == controls[idFiles] && !busy {
			activateRow()
			continue
		}
		if m.Message == 0x100 && m.Wparam == 0x4f && !busy { // Ctrl+O: open file or archive
			ctrl, _, _ := proc(user, "GetKeyState").Call(0x11)
			if int16(ctrl) < 0 {
				p := fileDialog(false, false, tr("Все файлы|*.*|Архивы (FAW, ZIP, RAR, 7z, ISO, TAR, GZ, BZ2, XZ, ZST)|*.faw;*.zip;*.rar;*.7z;*.iso;*.tar;*.gz;*.tgz;*.bz2;*.tbz2;*.xz;*.txz;*.zst;*.tzst||"), tr("Открыть файл или архив"), "", "")
				if len(p) > 0 {
					openPath(p[0])
				}
				continue
			}
		}
		if m.Message == 0x100 && m.Wparam == 0x08 && m.Hwnd == controls[idFiles] && !busy { // Backspace: up
			goUp()
			continue
		}
		handled, _, _ := proc(user, "IsDialogMessageW").Call(mainWindow, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
			proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	proc(gdi, "DeleteObject").Call(bg)
}

func doPreview(name string) {
	if busy {
		return
	}
	if !securityActionAllowed(tr("Просмотр файла")) {
		return
	}
	if e := previewAllowed(name); e != nil {
		message(tr("Безопасный просмотр"), e.Error(), 0x40)
		return
	}
	remaining := previewRoots[:0]
	for _, r := range previewRoots {
		if e := cleanupPreviewRoot(r); e != nil {
			remaining = append(remaining, r)
		}
	}
	previewRoots = remaining
	root, e := createPreviewRoot()
	if e != nil {
		message("Temp", e.Error(), 0x10)
		return
	}
	previewRoots = append(previewRoots, root)
	archive := currentPath
	approved := *currentAV
	consent := currentConsent
	ctx, cancel := context.WithCancel(context.Background())
	cancelWork = cancel
	taskKind = "preview"
	ctx = startUIWork(ctx, "prepare")
	setBusy(true)
	status(tr("Извлечение выбранного файла…"))
	go func() {
		var p string
		var e error
		if consent != nil {
			p, e = securePreviewWithConsent(ctx, archive, name, root, approved, *consent, notify)
		} else {
			p, e = securePreview(ctx, archive, name, root, approved, notify)
		}
		if e != nil {
			cleanupPreviewRoot(root)
		}
		mu.Lock()
		statusUpdates = append(statusUpdates, uiUpdate{done: true, err: e, path: p, preview: true})
		mu.Unlock()
		post.Call(mainWindow, wmUpdate, 0, 0)
	}()
}

func shutdownPreviews() {
	locked := []string{}
	for _, root := range previewRoots {
		if e := cleanupPreviewRoot(root); e != nil {
			locked = append(locked, root)
		}
	}
	if len(locked) > 0 {
		args := append([]string{"--cleanup-preview"}, locked...)
		cmd := exec.Command(programPath(), args...)
		cmd.Env = childEnvWithoutSecrets()
		if e := cmd.Start(); e == nil {
			cmd.Process.Release()
		}
	}
}
