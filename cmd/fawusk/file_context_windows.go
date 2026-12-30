package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	ctxPack       = 2301
	ctxExtract    = 2302
	ctxOpen       = 2303
	ctxProperties = 2304
	ctxCopy       = 2305
)

type lvHitTest struct {
	Point                point
	Flags                uint32
	Item, SubItem, Group int32
}

func fileContextMenu(position uintptr) {
	if busy {
		return
	}
	x, y := int32(int16(position&0xffff)), int32(int16((position>>16)&0xffff))
	if x == -1 && y == -1 {
		var r rect
		proc(user, "GetWindowRect").Call(controls[idFiles], uintptr(unsafe.Pointer(&r)))
		x, y = r.Left+scaled(80), r.Top+scaled(45)
	} else {
		hit := lvHitTest{Point: point{x, y}}
		proc(user, "ScreenToClient").Call(controls[idFiles], uintptr(unsafe.Pointer(&hit.Point)))
		result, _, _ := send.Call(controls[idFiles], 0x1039, 0, uintptr(unsafe.Pointer(&hit)))
		if int32(result) >= 0 {
			state, _, _ := send.Call(controls[idFiles], 0x102c, result, 2)
			if state&2 == 0 {
				v := lvItem{StateMask: 3}
				send.Call(controls[idFiles], 0x102b, ^uintptr(0), uintptr(unsafe.Pointer(&v)))
				v.State = 3
				send.Call(controls[idFiles], 0x102b, result, uintptr(unsafe.Pointer(&v)))
			}
		}
	}
	n := len(selectedTableRows())
	menu, _, _ := proc(user, "CreatePopupMenu").Call()
	defer proc(user, "DestroyMenu").Call(menu)
	add := func(id int, label string, allowed bool) {
		flags := uintptr(0)
		if !allowed {
			flags = 3
		}
		proc(user, "AppendMenuW").Call(menu, flags, uintptr(id), ptr(u(label)))
	}
	add(ctxPack, tr("Упаковать выбранное…"), currentKind == "dir" && n > 0)
	add(ctxExtract, tr("Распаковать выбранное…"), currentKind == "archive" && archiveReady && n > 0)
	proc(user, "AppendMenuW").Call(menu, 0x800, 0, 0)
	add(ctxOpen, tr("Открыть / Просмотреть"), n == 1)
	add(ctxProperties, tr("Свойства…"), n == 1)
	add(ctxCopy, tr("Копировать имя"), n > 0)
	action, _, _ := proc(user, "TrackPopupMenu").Call(menu, 0x102, uintptr(x), uintptr(y), 0, mainWindow, 0)
	fileContextAction(int(action))
}
func fileContextAction(action int) {
	if busy {
		return
	}
	switch action {
	case ctxPack:
		if currentKind == "dir" && len(selectedTableRows()) > 0 {
			doPack()
		}
	case ctxExtract:
		doUnpackChoice(true)
	case ctxOpen:
		if len(selectedTableRows()) == 1 {
			activateRow()
		}
	case ctxProperties:
		indexes := selectedTableRows()
		if len(indexes) != 1 {
			return
		}
		a := rows[indexes[0]]
		kind := fileKindCaption(iconKind(a))
		size := sizeText(a)
		if a.Directory {
			size = tr("Не вычисляется рекурсивно")
		}
		name := a.Name
		if currentKind == "dir" {
			name = filepath.Clean(name)
		}
		body := fmt.Sprintf(tr("Имя: %s\nТип: %s\nРазмер: %s\nДата изменения: %s"), name, kind, size, dateText(a))
		if currentKind == "archive" {
			body += "\n\n" + tr("Размер — исходный, не доля сжатых данных. Состояние проверки — в отчёте CustomAV.")
		}
		message(tr("Свойства"), body, 0x40)
	case ctxCopy:
		var names []string
		for _, i := range selectedTableRows() {
			names = append(names, tableName(rows[i]))
		}
		if len(names) > 0 {
			if e := clipboardText(strings.Join(names, "\r\n")); e != nil {
				message(tr("Буфер обмена"), e.Error(), 0x10)
			} else {
				status(tr("Имена скопированы"))
			}
		}
	}
}
func clipboardText(value string) error {
	utf := syscall.StringToUTF16(value)
	h, _, e := kernel.NewProc("GlobalAlloc").Call(2, uintptr(len(utf)*2))
	if h == 0 {
		return e
	}
	owned := true
	defer func() {
		if owned {
			kernel.NewProc("GlobalFree").Call(h)
		}
	}()
	p, _, e := kernel.NewProc("GlobalLock").Call(h)
	if p == 0 {
		return e
	}
	kernel.NewProc("RtlMoveMemory").Call(p, uintptr(unsafe.Pointer(&utf[0])), uintptr(len(utf)*2))
	kernel.NewProc("GlobalUnlock").Call(h)
	ok, _, e := proc(user, "OpenClipboard").Call(mainWindow)
	if ok == 0 {
		return e
	}
	defer proc(user, "CloseClipboard").Call()
	ok, _, e = proc(user, "EmptyClipboard").Call()
	if ok == 0 {
		return e
	}
	r, _, e := proc(user, "SetClipboardData").Call(13, h)
	if r == 0 {
		return e
	}
	owned = false
	return nil
}
