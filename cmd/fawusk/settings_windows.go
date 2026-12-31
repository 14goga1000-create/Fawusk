package main

import (
	"context"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

const idLanguage = 132

const (
	cfgTab = 2000 + iota
	cfgCPU
	cfgMemory
	cfgSave
	cfgCancel
	cfgReset
	cfgGenTitle
	cfgGenCPU
	cfgGenMem
	cfgGenNote
	cfgGenSec
	cfgUpdCurrent
	cfgUpdNote
	cfgCheck
	cfgUpdStatus
	cfgOpenUpdate
	cfgClose
	cfgWeak
)

const (
	tcmInsertItemW = 0x133E
	tcmSetCurSel   = 0x130C
	tcmGetCurSel   = 0x130B
	tcnSelChange   = 0xFFFFFDD9
)

type tcItemW struct {
	Mask      uint32
	State     uint32
	StateMask uint32
	Text      *uint16
	TextMax   int32
	Image     int32
	LParam    uintptr
}

var (
	cfgWindow           uintptr
	cfgControls         map[int]uintptr
	cfgRegistered       bool
	cfgManualUpdateURL  string
	cfgManualUpdateInfo updateInfo
)

func cfgControl(id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0x0, ptr(u(class)), ptr(u(caption)), 0x40000000|0x10000000|style, uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)), cfgWindow, uintptr(id), instance, 0)
	send.Call(r, 0x30, font, 1)
	cfgControls[id] = r
	return r
}

func cfgFill(s appSettings) {
	if s.WeakPC {
		send.Call(cfgControls[int(cfgWeak)], 0xF1, 1, 0)
	} else {
		send.Call(cfgControls[int(cfgWeak)], 0xF1, 0, 0)
	}
	cpu := map[int]int{0: 0, 1: 1, 2: 2, 4: 3}[s.CPU]
	mem := map[int]int{256: 0, 512: 1, 1024: 2, 2048: 3}[s.MemoryMiB]
	send.Call(cfgControls[int(cfgCPU)], 0x14e, uintptr(cpu), 0)
	send.Call(cfgControls[int(cfgMemory)], 0x14e, uintptr(mem), 0)
}
func cfgAddTab(hwnd uintptr, index int, text string) {
	it := tcItemW{Mask: 1, Text: u(text)}
	send.Call(hwnd, tcmInsertItemW, uintptr(index), uintptr(unsafe.Pointer(&it)))
}

func cfgShowTab(tab int) {
	gen := []uintptr{cfgGenTitle, cfgCPU, cfgGenCPU, cfgGenMem, cfgMemory, cfgGenNote, cfgGenSec, cfgWeak}
	genBtns := []uintptr{cfgReset, cfgSave, cfgCancel}
	upd := []uintptr{cfgUpdCurrent, cfgUpdNote, cfgCheck, cfgUpdStatus, cfgOpenUpdate, cfgClose}
	show := func(ids []uintptr, on bool) {
		v := uintptr(0)
		if on {
			v = 5
		}
		for _, id := range ids {
			if h := cfgControls[int(id)]; h != 0 {
				proc(user, "ShowWindow").Call(h, v)
			}
		}
	}
	show(gen, tab == 0)
	show(genBtns, tab == 0)
	show(upd, tab == 1)
}

func cfgProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x1:
		cfgWindow = h
		cfgControls = map[int]uintptr{}
		cfgManualUpdateURL = ""
		cfgManualUpdateInfo = updateInfo{}
		manualUpdateMu.Lock()
		manualUpdateValid = false
		manualUpdateMu.Unlock()
		tab := cfgControl(int(cfgTab), "SysTabControl32", "", 0x0, 12, 10, 532, 352)
		cfgAddTab(tab, 0, tr("Основные"))
		cfgAddTab(tab, 1, tr("Проверить на наличие обновлений"))
		send.Call(tab, tcmSetCurSel, 0, 0)
		cfgControl(int(cfgGenTitle), "STATIC", tr("Настройки ресурсов"), 0x0, 26, 56, 500, 24)
		cfgControl(int(cfgGenCPU), "STATIC", tr("Лимит потоков CPU"), 0x0, 26, 100, 230, 24)
		cfgControl(int(cfgCPU), "COMBOBOX", "", 0x10000|3|0x200000, 300, 95, 206, 160)
		for _, v := range []string{tr("Авто (все ядра)"), "1", "2", "4"} {
			send.Call(cfgControls[int(cfgCPU)], 0x143, 0, ptr(u(v)))
		}
		cfgControl(int(cfgGenMem), "STATIC", tr("Бюджет памяти"), 0x0, 26, 152, 230, 24)
		cfgControl(int(cfgMemory), "COMBOBOX", "", 0x10000|3|0x200000, 300, 147, 206, 160)
		for _, v := range []string{"256 MiB", "512 MiB", "1024 MiB", "2048 MiB"} {
			send.Call(cfgControls[int(cfgMemory)], 0x143, 0, ptr(u(v)))
		}
		cfgControl(int(cfgGenNote), "STATIC", tr("Мягкий бюджет памяти Go и число codec-потоков. Это не жёсткий лимит всей памяти процесса и не привязка к физическим ядрам. Память Windows и декодеров может превышать бюджет."), 0x0, 26, 202, 486, 78)
		cfgControl(int(cfgGenSec), "STATIC", tr("Безопасность CustomAV и очистка Temp не отключаются."), 0x0, 26, 286, 490, 36)
		cfgControl(int(cfgWeak), "BUTTON", tr("Режим слабого ПК: меньше иконок, анимаций и расхода CPU/памяти"), 0x10003, 26, 330, 490, 28)
		cfgControl(int(cfgUpdCurrent), "STATIC", tr("Текущая версия: ")+appVersion, 0x0, 26, 58, 490, 24)
		cfgControl(int(cfgUpdNote), "STATIC", tr("Проверка обновлений выполняется при запуске. Если выбрать «Позже», напоминание появится через 3 дня или раньше, если выйдет новая версия."), 0x0, 26, 96, 490, 62)
		cfgControl(int(cfgCheck), "BUTTON", tr("Проверить обновления"), 0x10000, 26, 174, 240, 34)
		openBtn := cfgControl(int(cfgOpenUpdate), "BUTTON", tr("Обновить"), 0x10000, 284, 174, 150, 34)
		enable.Call(openBtn, 0)
		cfgControl(int(cfgUpdStatus), "STATIC", "", 0x0, 26, 224, 490, 74)
		cfgControl(int(cfgReset), "BUTTON", tr("По умолчанию"), 0x10000, 24, 374, 152, 36)
		cfgControl(int(cfgSave), "BUTTON", tr("Сохранить"), 0x10000|1, 282, 374, 110, 36)
		cfgControl(int(cfgCancel), "BUTTON", tr("Отмена"), 0x10000, 400, 374, 110, 36)
		cfgControl(int(cfgClose), "BUTTON", tr("Закрыть"), 0x10000, 400, 374, 110, 36)
		cfgFill(currentSettings())
		cfgShowTab(0)
		return 0
	case 0x111:
		id := int(w & 0xffff)
		switch id {
		case int(cfgSave):
			c, _, _ := send.Call(cfgControls[int(cfgCPU)], 0x147, 0, 0)
			m, _, _ := send.Call(cfgControls[int(cfgMemory)], 0x147, 0, 0)
			if c > 3 || m > 3 {
				return 0
			}
			cur := currentSettings()
			cur.CPU = []int{0, 1, 2, 4}[c]
			cur.MemoryMiB = []int{256, 512, 1024, 2048}[m]
			weakChecked, _, _ := send.Call(cfgControls[int(cfgWeak)], 0xF0, 0, 0)
			cur.WeakPC = weakChecked == 1
			if cur.WeakPC {
				cur.WeakPrompted = true
			}
			if e := commitSettings(cur); e != nil {
				proc(user, "MessageBoxW").Call(h, ptr(u(tr("Не удалось сохранить настройки. Изменения не применены.")+"\n\n"+e.Error())), ptr(u(tr("Настройки"))), 0x10)
				return 0
			}
			proc(user, "DestroyWindow").Call(h)
			status(resourceSummary())
		case int(cfgCancel), 2:
			proc(user, "DestroyWindow").Call(h)
		case int(cfgClose):
			proc(user, "DestroyWindow").Call(h)
		case int(cfgReset):
			def := defaultSettings()
			def.Language = currentSettings().Language
			cfgFill(def)
		case int(cfgOpenUpdate):
			if cfgManualUpdateURL != "" {
				info := cfgManualUpdateInfo
				proc(user, "DestroyWindow").Call(h)
				if updateDownloadAvailable(info) {
					queueWindowsUpdateInstall(info)
				} else {
					openUpdateURL(cfgManualUpdateURL)
				}
			}
		case int(cfgCheck):
			status := cfgControls[int(cfgUpdStatus)]
			enable.Call(cfgControls[int(cfgCheck)], 0)
			setText.Call(status, ptr(u(tr("Проверка…"))))
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
				info, ok, e := checkLatestUpdate(ctx)
				cancel()
				manualUpdateMu.Lock()
				manualUpdateInfo, manualUpdateOK, manualUpdateErr, manualUpdateValid = info, ok, e, true
				manualUpdateMu.Unlock()
				proc(user, "PostMessageW").Call(h, wmManualUpdateCheck, 0, 0)
			}()
		}
		return 0
	case 0x4E:
		if l != 0 {
			var nm struct {
				hwndFrom uintptr
				idFrom   uintptr
				code     uint32
			}
			kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&nm)), l, unsafe.Sizeof(nm))
			if nm.idFrom == cfgTab && nm.code == tcnSelChange {
				sel, _, _ := send.Call(cfgControls[int(cfgTab)], tcmGetCurSel, 0, 0)
				cfgShowTab(int(sel))
				return 0
			}
		}
	case wmManualUpdateCheck:
		manualUpdateMu.Lock()
		valid := manualUpdateValid
		info, ok, e := manualUpdateInfo, manualUpdateOK, manualUpdateErr
		manualUpdateValid = false
		manualUpdateMu.Unlock()
		if !valid || cfgWindow == 0 {
			return 0
		}
		enable.Call(cfgControls[int(cfgCheck)], 1)
		status := cfgControls[int(cfgUpdStatus)]
		openBtn := cfgControls[int(cfgOpenUpdate)]
		if e != nil {
			enable.Call(openBtn, 0)
			cfgManualUpdateURL = ""
			cfgManualUpdateInfo = updateInfo{}
			setText.Call(status, ptr(u(fmt.Sprintf(tr("Не удалось проверить обновления: %s"), e.Error()))))
		} else if !ok {
			enable.Call(openBtn, 0)
			cfgManualUpdateURL = ""
			cfgManualUpdateInfo = updateInfo{}
			setText.Call(status, ptr(u(fmt.Sprintf(tr("У вас установлена последняя версия: %s"), appVersion))))
		} else {
			cfgManualUpdateURL = info.URL
			cfgManualUpdateInfo = info
			enable.Call(openBtn, 1)
			setText.Call(status, ptr(u(fmt.Sprintf(tr("Доступна новая версия: %s"), info.Label))))
		}
		return 0
	case 0x138:
		proc(gdi, "SetBkMode").Call(w, 1)
		proc(gdi, "SetTextColor").Call(w, 0x00392C20)
		return bg
	case 0x10:
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 0x2:
		cfgWindow = 0
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

// showSettings opens the modal settings window with the general tab and the
// "Check for updates" tab. Updates are checked silently at startup; the tab
// only reports results when the user presses the check button.
func showSettings() {
	if busy {
		return
	}
	if !cfgRegistered {
		cl := wc{Size: uint32(unsafe.Sizeof(wc{})), WndProc: syscall.NewCallback(cfgProc), Instance: instance, Background: bg, Class: u("FawuskSettingsWindow")}
		r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl)))
		if r == 0 {
			return
		}
		cfgRegistered = true
	}
	var parent rect
	proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&parent)))
	w := scaled(556)
	h := scaled(470)
	x := parent.Left + (parent.Right-parent.Left-w)/2
	y := parent.Top + (parent.Bottom-parent.Top-h)/2
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskSettingsWindow")), ptr(u(tr("Настройки — Fawusk"))), 0x00C80000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	applyWindowChrome(hwnd)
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

func localizeUI() {
	for id, s := range map[int]string{idAdd: tr("Открыть…"), idUp: tr("Вверх"), idFormatLabel: tr("Формат архива"), idLevelLabel: tr("Сжатие"), idPack: tr("Упаковать"), idUnpack: tr("Распаковать…"), idCancel: tr("Отмена"), idSecurityReport: tr("Отчёт…")} {
		setText.Call(controls[id], ptr(u(s)))
	}
	for id, values := range map[int][]string{idFormat: archiveFormatLabels(), idLevel: {tr("Быстрый"), tr("Хороший"), tr("Максимальный")}} {
		selected, _, _ := send.Call(controls[id], 0x147, 0, 0)
		if selected >= uintptr(len(values)) {
			selected = 0
		}
		send.Call(controls[id], 0x14b, 0, 0)
		for _, s := range values {
			send.Call(controls[id], 0x143, 0, ptr(u(s)))
		}
		send.Call(controls[id], 0x14e, selected, 0)
	}
	for i, s := range []string{tr("Имя"), tr("Размер"), tr("Дата изменения")} {
		col := lvColumn{Mask: 4, Text: ptr(u(s))}
		send.Call(controls[idFiles], 0x1060, uintptr(i), uintptr(unsafe.Pointer(&col)))
	}
	lang := 0
	if currentSettings().Language == "EN" {
		lang = 1
	}
	send.Call(controls[idLanguage], 0x14e, uintptr(lang), 0)
	refresh()
	status(resourceSummary())
}
func changeLanguage() {
	n, _, _ := send.Call(controls[idLanguage], 0x147, 0, 0)
	if n > 1 {
		return
	}
	s := currentSettings()
	s.Language = []string{"RU", "EN"}[n]
	if e := commitSettings(s); e != nil {
		message(tr("Настройки"), tr("Не удалось сохранить настройки. Изменения не применены.")+"\n\n"+e.Error(), 0x10)
	}
	localizeUI()
}
