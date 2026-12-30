package main

// Visual polish for the native Win32 window: rounded window corners and
// title-bar colors on Windows 11 (ignored silently on Windows 10), vector
// logo, owner-drawn flat buttons, rounded security banner card and modern
// progress/list colors. Control IDs, texts and behavior stay unchanged.
import (
	"syscall"
	"unsafe"
)

var dwmapi = syscall.NewLazyDLL("dwmapi.dll")

// applyWindowChrome blends the title bar with the app background and rounds
// the window corners on Windows 11. Older Windows versions simply ignore the
// unknown DWMWA attributes.
func applyWindowChrome(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	set := func(attr uintptr, value uint32) {
		dwmapi.NewProc("DwmSetWindowAttribute").Call(hwnd, attr, uintptr(unsafe.Pointer(&value)), 4)
	}
	set(33, 2)          // DWMWA_WINDOW_CORNER_PREFERENCE = DWMWCP_ROUND
	set(34, 0x00EEE8E3) // DWMWA_BORDER_COLOR #E3E8EE
	set(35, 0x00F9F8F7) // DWMWA_CAPTION_COLOR #F7F8F9 (matches client bg)
	set(36, 0x00392C20) // DWMWA_TEXT_COLOR #202C39
}

type paintStruct struct {
	Hdc      uintptr
	Erase    int32
	Paint    rect
	Restore  int32
	Inc      int32
	Reserved [32]byte
}

// roundFill paints a rounded rectangle with a 1px border in the same or a
// different color. radius is the corner radius in pixels.
func roundFill(dc uintptr, l, t, r, b, radius int32, fill, border uint32) {
	if r <= l || b <= t {
		return
	}
	if radius < 1 {
		radius = 1
	}
	brush := iconBrush(fill)
	pen, _, _ := proc(gdi, "CreatePen").Call(0, 1, uintptr(border))
	oldBrush, _, _ := proc(gdi, "SelectObject").Call(dc, brush)
	oldPen, _, _ := proc(gdi, "SelectObject").Call(dc, pen)
	proc(gdi, "RoundRect").Call(dc, uintptr(l), uintptr(t), uintptr(r), uintptr(b), uintptr(radius*2), uintptr(radius*2))
	proc(gdi, "SelectObject").Call(dc, oldPen)
	proc(gdi, "SelectObject").Call(dc, oldBrush)
	proc(gdi, "DeleteObject").Call(pen)
}

func fillRect(dc uintptr, r rect, color uint32) {
	proc(user, "FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), iconBrush(color))
}

// drawMainBackground paints the window background and the rounded card that
// sits behind the transparent CustomAV status static.
func drawMainBackground(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := proc(user, "BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	defer proc(user, "EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	var client rect
	proc(user, "GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&client)))
	fillRect(hdc, client, 0x00F9F8F7)
	if h := controls[idSecurity]; h != 0 {
		visible, _, _ := proc(user, "IsWindowVisible").Call(h)
		if visible != 0 {
			var r rect
			if ok, _, _ := proc(user, "GetWindowRect").Call(h, uintptr(unsafe.Pointer(&r))); ok != 0 {
				proc(user, "MapWindowPoints").Call(0, hwnd, uintptr(unsafe.Pointer(&r)), 2)
				_, banner := securityColors()
				r.Left -= scaled(bannerIconCol)
				roundFill(hdc, r.Left, r.Top, r.Right, r.Bottom, scaled(10), banner, banner)
				d := int32(scaled(24))
				ix := r.Left + int32(scaled(bannerIconCol-24))/2
				iy := r.Top + (r.Bottom-r.Top-d)/2
				drawBannerIcon(hdc, ix, iy, d)
			}
		}
	}
}

// bannerIconCol is the width reserved for the status icon at the left of the
// rounded CustomAV banner card; the static text control is shifted by it.
const bannerIconCol = 34

func drawBannerIcon(dc uintptr, x, y, d int32) {
	state := securityState()
	fg, _ := securityColors()
	brush := iconBrush(fg)
	pen, _, _ := proc(gdi, "CreatePen").Call(0, 1, uintptr(fg))
	oldB, _, _ := proc(gdi, "SelectObject").Call(dc, brush)
	oldP, _, _ := proc(gdi, "SelectObject").Call(dc, pen)
	proc(gdi, "Ellipse").Call(dc, uintptr(x), uintptr(y), uintptr(x+d), uintptr(y+d))
	proc(gdi, "SelectObject").Call(dc, oldP)
	proc(gdi, "SelectObject").Call(dc, oldB)
	proc(gdi, "DeleteObject").Call(pen)
	if state == "clear" {
		w := int(max(2, int(scaled(2))))
		wpen, _, _ := proc(gdi, "CreatePen").Call(0, uintptr(w), 0x00FFFFFF)
		op, _, _ := proc(gdi, "SelectObject").Call(dc, wpen)
		proc(gdi, "MoveToEx").Call(dc, uintptr(x+d*30/100), uintptr(y+d*52/100), 0)
		proc(gdi, "LineTo").Call(dc, uintptr(x+d*44/100), uintptr(y+d*66/100))
		proc(gdi, "LineTo").Call(dc, uintptr(x+d*70/100), uintptr(y+d*37/100))
		proc(gdi, "SelectObject").Call(dc, op)
		proc(gdi, "DeleteObject").Call(wpen)
		return
	}
	glyph := "!"
	if state == "review" {
		glyph = "?"
	}
	proc(gdi, "SetBkMode").Call(dc, 1)
	proc(gdi, "SetTextColor").Call(dc, 0x00FFFFFF)
	f := buttonFont
	if f == 0 {
		f = font
	}
	of, _, _ := proc(gdi, "SelectObject").Call(dc, f)
	rc := rect{x, y - int32(scaled(1)), x + d, y + d}
	proc(user, "DrawTextW").Call(dc, ptr(u(glyph)), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), 0x1|0x4|0x20|0x800)
	proc(gdi, "SelectObject").Call(dc, of)
}

var buttonHover = map[uintptr]bool{}
var buttonOldProc = map[uintptr]uintptr{}

type trackMouseEvent struct {
	Size, Flags uint32
	Hwnd        uintptr
	HoverTime   uint32
}

// installButtonHover subclasses an owner-drawn button to track mouse hover so
// drawButton can paint a hover state. All messages are forwarded unchanged.
func installButtonHover(h uintptr) {
	if h == 0 || buttonOldProc[h] != 0 {
		return
	}
	old, _, _ := proc(user, "SetWindowLongPtrW").Call(h, ^uintptr(3), syscall.NewCallback(buttonProc))
	if old != 0 {
		buttonOldProc[h] = old
	}
}

func buttonProc(hwnd uintptr, m uint32, w, l uintptr) uintptr {
	switch m {
	case 0x200: // WM_MOUSEMOVE
		if !buttonHover[hwnd] {
			buttonHover[hwnd] = true
			tme := trackMouseEvent{Size: uint32(unsafe.Sizeof(trackMouseEvent{})), Flags: 2, Hwnd: hwnd}
			proc(user, "TrackMouseEvent").Call(uintptr(unsafe.Pointer(&tme)))
			proc(user, "InvalidateRect").Call(hwnd, 0, 0)
		}
	case 0x2a3: // WM_MOUSELEAVE
		if buttonHover[hwnd] {
			buttonHover[hwnd] = false
			proc(user, "InvalidateRect").Call(hwnd, 0, 0)
		}
	case 2: // WM_DESTROY
		delete(buttonHover, hwnd)
		delete(buttonOldProc, hwnd)
	}
	old := buttonOldProc[hwnd]
	if old == 0 {
		return 0
	}
	r, _, _ := proc(user, "CallWindowProcW").Call(old, hwnd, uintptr(m), w, l)
	return r
}

// drawLogo paints the Fawusk mark (blue rounded square, white F, light dot)
// inside bounds.
func drawLogo(dc uintptr, bounds rect) {
	w := bounds.Right - bounds.Left
	h := bounds.Bottom - bounds.Top
	size := w
	if h < size {
		size = h
	}
	if size <= 0 {
		return
	}
	x := bounds.Left + (w-size)/2
	y := bounds.Top + (h-size)/2
	px := func(v int32) int32 { return x + v*size/42 }
	py := func(v int32) int32 { return y + v*size/42 }
	blue := uint32(0x00DE8327)
	roundFill(dc, x, y, x+size, y+size, size/5, blue, blue)
	whiteC := uint32(0x00FFFFFF)
	dot := uint32(0x00F5D8BB)
	bar := func(x0, y0, x1, y1 int32, c uint32) {
		rad := (x1 - x0) * size / 42 / 3
		if rad < 1 {
			rad = 1
		}
		roundFill(dc, px(x0), py(y0), px(x1), py(y1), rad, c, c)
	}
	bar(9, 8, 15, 34, whiteC)  // stem
	bar(9, 8, 32, 15, whiteC)  // top bar
	bar(9, 19, 26, 26, whiteC) // middle bar
	bar(28, 27, 34, 34, dot)   // dot
}

// drawItemProc dispatches WM_DRAWITEM: list rows, the vector logo and
// owner-drawn buttons.
func drawItemProc(lp uintptr) uintptr {
	var a drawItem
	kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&a)), lp, unsafe.Sizeof(a))
	switch int(a.ID) {
	case idFiles:
		return drawFileRow(lp)
	case idLogo:
		drawLogo(a.DC, a.Bounds)
		return 1
	}
	return drawButton(a)
}

// drawButton renders flat rounded buttons: accent-filled primary actions and
// white outlined secondary actions with pressed, focused and disabled states.
func drawButton(a drawItem) uintptr {
	if a.Window == 0 {
		return 0
	}
	id := int(a.ID)
	primary := id == idPack || id == idUnpack
	disabled := a.State&0x4 != 0 // ODS_DISABLED
	pressed := a.State&0x1 != 0  // ODS_SELECTED
	focused := a.State&0x10 != 0 // ODS_FOCUS
	hovered := buttonHover[a.Window]
	const (
		accent     = uint32(0x00DE8327) // #2783DE
		accentDown = uint32(0x00BF6B1B) // #1B6BBF
		accentOver = uint32(0x00EA9032) // #3290EA
		dark       = uint32(0x00392C20) // #202C39
		borderLine = uint32(0x00E8DDD3) // #D3DDE8
	)
	var fill, border, textColor uint32
	if primary {
		textColor = 0x00FFFFFF
		fill, border = accent, accent
		if pressed {
			fill, border = accentDown, accentDown
		} else if hovered && !disabled {
			fill, border = accentOver, accentOver
		}
		if disabled {
			fill, border = uint32(0x00E0D2C4), uint32(0x00E0D2C4) // #C4D2E0
			textColor = 0x00F7FAFD
		}
	} else {
		textColor = dark
		fill, border = 0x00FFFFFF, borderLine
		if pressed {
			fill = 0x00F8F1EA // #EAF1F8
		} else if hovered && !disabled {
			fill = 0x00FEF8F3 // #F3F8FE
		}
		if disabled {
			fill, border, textColor = 0x00FAF7F4, 0x00F0ECE7, 0x00B4A79A
		} else if focused || (hovered && !pressed) {
			border = accent
		}
	}
	l, t, r, b := a.Bounds.Left, a.Bounds.Top, a.Bounds.Right, a.Bounds.Bottom
	roundFill(a.DC, l, t, r, b, scaled(10), fill, border)
	proc(gdi, "SetBkMode").Call(a.DC, 1)
	proc(gdi, "SetTextColor").Call(a.DC, uintptr(textColor))
	f := buttonFont
	if f == 0 {
		f = font
	}
	old, _, _ := proc(gdi, "SelectObject").Call(a.DC, f)
	caption := text(a.Window)
	rc := a.Bounds
	proc(user, "DrawTextW").Call(a.DC, ptr(u(caption)), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), 0x1|0x4|0x20|0x800)
	proc(gdi, "SelectObject").Call(a.DC, old)
	return 1
}
