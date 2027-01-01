package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	mgrIDHeading = 5200
	mgrIDList    = 5201
	mgrIDTitle   = 5202
	mgrIDPass    = 5203
	mgrIDLabelT  = 5204
	mgrIDLabelP  = 5205
	mgrIDNote    = 5206
	mgrIDStatus  = 5207
	mgrIDAdd     = 5210
	mgrIDSave    = 5211
	mgrIDMore    = 5212
	mgrIDClose   = 5213

	mgrCmdOpen   = 5301
	mgrCmdCopy   = 5302
	mgrCmdRename = 5303
	mgrCmdPass   = 5304
	mgrCmdRemove = 5305
	mgrCmdForget = 5306
)

var (
	desktopArchiveManager *archiveManager
	managerRegistered     bool
	managerHwnd           uintptr
	managerList           uintptr
	managerTitle          uintptr
	managerPassword       uintptr
	managerStatus         uintptr
	managerAdd            uintptr
	managerSave           uintptr
	managerMore           uintptr
	managerClose          uintptr
	managerRequestPath    string
	managerRequestPass    string
	pendingOpenPassword   string
	activeArchivePassword string
)

func archiveManagerInstance() *archiveManager {
	if desktopArchiveManager == nil {
		desktopArchiveManager = loadArchiveManager()
	}
	return desktopArchiveManager
}

func managerControl(id int, class, caption string, style uintptr, x, y, w, h int) uintptr {
	r, _, _ := createWindow.Call(0, ptr(u(class)), ptr(u(caption)), 0x50000000|style,
		uintptr(scaled(x)), uintptr(scaled(y)), uintptr(scaled(w)), uintptr(scaled(h)),
		managerHwnd, uintptr(id), 0, 0)
	if r != 0 {
		send.Call(r, 0x30, font, 1)
	}
	return r
}

func managerSelectedIndex() int {
	if managerList == 0 {
		return -1
	}
	r, _, _ := send.Call(managerList, 0x100c, ^uintptr(0), 2)
	i := int32(r)
	if i < 0 {
		return -1
	}
	return int(i)
}

func managerSelectRow(index int) {
	if managerList == 0 || index < 0 {
		return
	}
	item := lvItem{State: 3, StateMask: 3}
	send.Call(managerList, 0x102b, uintptr(index), uintptr(unsafe.Pointer(&item)))
}

func managerSetStatus(s string) {
	if managerStatus != 0 {
		setText.Call(managerStatus, ptr(u(s)))
	}
}

func managerSyncFields() {
	if managerTitle == 0 || managerPassword == 0 {
		return
	}
	mgr := archiveManagerInstance()
	items := mgr.List()
	idx := managerSelectedIndex()
	if idx < 0 || idx >= len(items) {
		setText.Call(managerTitle, ptr(u("")))
		setText.Call(managerPassword, ptr(u("")))
		enable.Call(managerSave, 0)
		enable.Call(managerMore, 0)
		return
	}
	enable.Call(managerSave, 1)
	enable.Call(managerMore, 1)
	setText.Call(managerTitle, ptr(u(items[idx].Title)))
	setText.Call(managerPassword, ptr(u(mgr.Password(idx))))
	managerSetStatus(items[idx].Path)
}

func managerRefreshList() {
	if managerList == 0 {
		return
	}
	prev := managerSelectedIndex()
	send.Call(managerList, 0x1009, 0, 0)
	mgr := archiveManagerInstance()
	items := mgr.List()
	for i, a := range items {
		it := lvItem{Mask: 1, Item: int32(i), Text: ptr(u(a.Title))}
		send.Call(managerList, 0x104d, 0, uintptr(unsafe.Pointer(&it)))
		sub := lvItem{Item: int32(i), SubItem: 1, Text: ptr(u(a.Path))}
		send.Call(managerList, 0x1074, uintptr(i), uintptr(unsafe.Pointer(&sub)))
		pw := tr("Не задан")
		if mgr.Password(i) != "" {
			pw = tr("Сохранён")
		}
		sub = lvItem{Item: int32(i), SubItem: 2, Text: ptr(u(pw))}
		send.Call(managerList, 0x1074, uintptr(i), uintptr(unsafe.Pointer(&sub)))
	}
	if len(items) == 0 {
		managerSyncFields()
		managerSetStatus(tr("Нет сохранённых архивов. Откройте архив и добавьте его сюда."))
		return
	}
	if prev < 0 || prev >= len(items) {
		prev = 0
	}
	managerSelectRow(prev)
	managerSyncFields()
}

func managerAddCurrent() {
	if currentKind != "archive" || currentPath == "" {
		message(tr("Менеджер архивов"), tr("Сейчас архив не открыт"), 0x30)
		return
	}
	title := strings.TrimSuffix(filepath.Base(currentPath), filepath.Ext(currentPath))
	idx, err := archiveManagerInstance().Add(title, currentPath, activeArchivePassword)
	if err != nil {
		message(tr("Менеджер архивов"), err.Error(), 0x30)
		return
	}
	managerRefreshList()
	managerSelectRow(idx)
	managerSyncFields()
}

func managerSaveSelected() {
	idx := managerSelectedIndex()
	if idx < 0 {
		message(tr("Менеджер архивов"), tr("Архив не выбран"), 0x30)
		return
	}
	title := f4Text(managerTitle)
	pw := f4Text(managerPassword)
	if err := archiveManagerInstance().Update(idx, title, pw); err != nil {
		message(tr("Менеджер архивов"), err.Error(), 0x30)
		return
	}
	managerRefreshList()
	managerSelectRow(idx)
	managerSyncFields()
}

func managerRemoveSelected() {
	idx := managerSelectedIndex()
	if idx < 0 {
		return
	}
	if err := archiveManagerInstance().Remove(idx); err != nil {
		message(tr("Менеджер архивов"), err.Error(), 0x30)
		return
	}
	managerRefreshList()
}

func managerOpenSelected() {
	idx := managerSelectedIndex()
	items := archiveManagerInstance().List()
	if idx < 0 || idx >= len(items) {
		return
	}
	managerRequestPath = items[idx].Path
	managerRequestPass = archiveManagerInstance().Password(idx)
	proc(user, "DestroyWindow").Call(managerHwnd)
}

func managerFocus(h uintptr) {
	if h != 0 {
		proc(user, "SetFocus").Call(h)
		send.Call(h, 0xB1, 0, ^uintptr(0))
	}
}

func managerOpenMenu() {
	idx := managerSelectedIndex()
	if idx < 0 {
		return
	}
	menu, _, _ := proc(user, "CreatePopupMenu").Call()
	if menu == 0 {
		return
	}
	defer proc(user, "DestroyMenu").Call(menu)
	add := func(flags uintptr, id int, label string) {
		proc(user, "AppendMenuW").Call(menu, flags, uintptr(id), ptr(u(label)))
	}
	add(0, mgrCmdOpen, tr("Открыть"))
	add(0, mgrCmdCopy, tr("Копировать путь"))
	add(0x800, 0, "")
	add(0, mgrCmdRename, tr("Сменить название"))
	add(0, mgrCmdPass, tr("Задать пароль"))
	if archiveManagerInstance().Password(idx) != "" {
		add(0, mgrCmdForget, tr("Убрать пароль из памяти"))
	}
	add(0, mgrCmdRemove, tr("Удалить из списка"))
	var r rect
	proc(user, "GetWindowRect").Call(managerMore, uintptr(unsafe.Pointer(&r)))
	action, _, _ := proc(user, "TrackPopupMenu").Call(menu, 0x102, uintptr(r.Left), uintptr(r.Bottom), 0, managerHwnd, 0)
	switch int(action) {
	case mgrCmdOpen:
		managerOpenSelected()
	case mgrCmdCopy:
		items := archiveManagerInstance().List()
		if idx < len(items) {
			if err := clipboardText(items[idx].Path); err != nil {
				message(tr("Менеджер архивов"), err.Error(), 0x30)
			} else {
				managerSetStatus(tr("Путь скопирован"))
			}
		}
	case mgrCmdRename:
		managerFocus(managerTitle)
	case mgrCmdPass:
		managerFocus(managerPassword)
	case mgrCmdForget:
		archiveManagerInstance().ForgotPassword(idx)
		managerRefreshList()
		managerSelectRow(idx)
		managerSyncFields()
	case mgrCmdRemove:
		managerRemoveSelected()
	}
}

func managerProc(h uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x1:
		managerHwnd = h
		managerList = 0
		managerControl(mgrIDHeading, "STATIC", tr("Менеджер архивов"), 0x0, 16, 12, 580, 24)
		send.Call(managerHwnd, 0x0, 0, 0)
		managerList = managerControl(mgrIDList, "SysListView32", "", 0x00800000|0x1|0x4|0x8, 16, 42, 588, 210)
		managerControl(mgrIDNote, "STATIC", tr("Пароли хранятся только в памяти до закрытия Fawusk."), 0x0, 16, 258, 588, 18)
		managerStatus = managerControl(mgrIDStatus, "STATIC", "", 0x0, 16, 280, 588, 20)
		managerControl(mgrIDLabelT, "STATIC", tr("Название"), 0x0, 16, 312, 70, 22)
		managerTitle = managerControl(mgrIDTitle, "EDIT", "", 0x00800000|0x80, 88, 308, 240, 24)
		managerControl(mgrIDLabelP, "STATIC", tr("Пароль"), 0x0, 342, 312, 58, 22)
		managerPassword = managerControl(mgrIDPass, "EDIT", "", 0x00800000|0x80|0x20, 402, 308, 202, 24)
		managerAdd = managerControl(mgrIDAdd, "BUTTON", tr("Добавить текущий"), 0x0, 16, 350, 140, 30)
		managerSave = managerControl(mgrIDSave, "BUTTON", tr("Сохранить"), 0x0, 164, 350, 100, 30)
		managerMore = managerControl(mgrIDMore, "BUTTON", "⋮", 0x0, 272, 350, 40, 30)
		managerClose = managerControl(mgrIDClose, "BUTTON", tr("Закрыть"), 0x0, 508, 350, 96, 30)
		if managerList != 0 {
			send.Call(managerList, 0x1036, 0x20, 0x20)
			cols := []struct {
				title string
				width int
			}{{tr("Название"), 170}, {tr("Путь"), 290}, {tr("Пароль"), 110}}
			for i, c := range cols {
				col := lvColumn{Mask: 0xf, Format: 0, Width: scaled(c.width), SubItem: int32(i), Text: ptr(u(c.title))}
				send.Call(managerList, 0x1061, uintptr(i), uintptr(unsafe.Pointer(&col)))
			}
		}
		managerRefreshList()
		return 0
	case 0x111:
		id := int(w & 0xffff)
		switch id {
		case mgrIDAdd:
			managerAddCurrent()
		case mgrIDSave:
			managerSaveSelected()
		case mgrIDMore:
			managerOpenMenu()
		case mgrIDClose:
			proc(user, "DestroyWindow").Call(h)
		}
		return 0
	case 0x4e:
		if l == 0 {
			return 0
		}
		var nm nmHeader
		kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&nm)), l, unsafe.Sizeof(nm))
		if nm.ID == mgrIDList {
			switch nm.Code {
			case 0xffffff9b:
				managerSyncFields()
			case 0xfffffffd:
				managerOpenSelected()
			}
		}
		return 0
	case 0x10:
		proc(user, "DestroyWindow").Call(h)
		return 0
	case 0x2:
		managerHwnd = 0
		managerList = 0
		return 0
	}
	r, _, _ := defWindow.Call(h, uintptr(m), w, l)
	return r
}

func showArchiveManager() {
	if busy || mainWindow == 0 || modalWindowOpen() {
		return
	}
	if !managerRegistered {
		cl := wc{
			Size:       uint32(unsafe.Sizeof(wc{})),
			WndProc:    syscall.NewCallback(managerProc),
			Instance:   instance,
			Background: bg,
			Class:      u("FawuskArchiveManagerWindow"),
		}
		if r, _, _ := proc(user, "RegisterClassExW").Call(uintptr(unsafe.Pointer(&cl))); r == 0 {
			message(tr("Менеджер архивов"), tr("Не удалось открыть менеджер архивов"), 0x10)
			return
		}
		managerRegistered = true
	}
	managerRequestPath = ""
	managerRequestPass = ""
	var pr rect
	proc(user, "GetWindowRect").Call(mainWindow, uintptr(unsafe.Pointer(&pr)))
	w, h := scaled(620), scaled(410)
	x := pr.Left + (pr.Right-pr.Left-w)/2
	y := pr.Top + (pr.Bottom-pr.Top-h)/2
	hwnd, _, _ := createWindow.Call(0x1, ptr(u("FawuskArchiveManagerWindow")), ptr(u(tr("Менеджер архивов"))),
		0x00C80000, uintptr(x), uintptr(y), uintptr(w), uintptr(h), mainWindow, 0, instance, 0)
	if hwnd == 0 {
		return
	}
	applyWindowChrome(hwnd)
	defer resumePendingUpdates()
	enable.Call(mainWindow, 0)
	proc(user, "ShowWindow").Call(hwnd, 5)
	var m msg
	for {
		if r, _, _ := proc(user, "IsWindow").Call(hwnd); r == 0 {
			break
		}
		r, _, _ := proc(user, "GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			finishModalLoop(int32(r), m.Wparam, hwnd)
			break
		}
		if r, _, _ := proc(user, "IsWindow").Call(hwnd); r == 0 {
			break
		}
		if r, _, _ := proc(user, "IsDialogMessageW").Call(hwnd, uintptr(unsafe.Pointer(&m))); r != 0 {
			continue
		}
		proc(user, "TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
		proc(user, "DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		if r, _, _ := proc(user, "IsWindow").Call(hwnd); r == 0 {
			break
		}
	}
	enable.Call(mainWindow, 1)
	proc(user, "SetForegroundWindow").Call(mainWindow)
	if managerRequestPath != "" {
		p := managerRequestPath
		pw := managerRequestPass
		managerRequestPath = ""
		managerRequestPass = ""
		openPathWithPassword(p, pw)
	}
}

func openPathWithPassword(p, password string) {
	pendingOpenPassword = password
	openPath(p)
	if pendingOpenPassword != "" {
		pendingOpenPassword = ""
	}
}
