package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"
)

const (
	idSecurity       = 129
	idSecurityReport = 130
	idRisk           = 131
)

var currentAV *avResult
var avPhase string
var currentConsent *avConsent

func avCaption() string {
	if currentKind != "archive" {
		return tr("  CustomAV · проверка при открытии и создании архива\n  Статический анализ, без запуска файлов")
	}
	if avPhase != "" {
		return "  " + avPhase + tr("\n  Файлы не запускаются · можно отменить проверку")
	}
	if currentAV == nil {
		return tr("  Архив не проверен\n  Просмотр файлов и распаковка недоступны")
	}
	detail := fmt.Sprintf(tr("Проверено записей: %d · покрытие: %s · подробности в отчёте"), len(currentAV.Files), avCoverageShort(currentAV.Coverage))
	if currentAV.blocked() {
		names := []string{}
		seen := map[string]bool{}
		for _, f := range currentAV.Findings {
			if (f.Category == "malware" || f.Category == "test") && !seen[f.Path] {
				seen[f.Path] = true
				names = append(names, avShort(f.Path, 42))
				if len(names) == 2 {
					break
				}
			}
		}
		if len(names) > 0 {
			detail = tr("Файлы: ") + avShort(strings.Join(names, "; "), 78)
		}
	}
	return "  " + avShort(currentAV.label(), 62) + "\n  " + avShort(detail, 65)
}
func securityState() string {
	state := "incomplete"
	if currentKind == "archive" && currentAV != nil && avPhase == "" {
		state = currentAV.state()
	}
	return state
}
func securityColors() (uint32, uint32) {
	switch securityState() {
	case "clear":
		return 0x00446824, 0x00ECF1E8
	case "blocked":
		return 0x0025259C, 0x00E7E9FC
	case "test", "review":
		return 0x001F5278, 0x00DEEBFB
	default:
		return 0x00544E48, 0x00EDEFF0
	}
}
func refreshSecurity() {
	if currentKind != "archive" || currentAV == nil {
		cachedAV = nil
		cachedEntryStates = nil
		cachedAVCount = 0
	}
	layout()
	show(idRisk, currentKind == "archive" && currentAV != nil && currentAV.overridePossible() && (!currentAV.permitted() || currentAV.ReviewSignal > 0))
	enable.Call(controls[idRisk], boolParam(!busy))
	caption := tr("Всё равно")
	if uiConsentActive() {
		caption = tr("Снять риск")
	}
	setText.Call(controls[idRisk], ptr(u(caption)))
	setText.Call(controls[idSecurity], ptr(u(avCaption())))
	enable.Call(controls[idSecurityReport], boolParam(!busy && currentKind == "archive" && currentAV != nil))
	proc(user, "InvalidateRect").Call(controls[idSecurity], 0, 1)
	if mainWindow != 0 {
		proc(user, "InvalidateRect").Call(mainWindow, 0, 0)
	}
}
func securityActionAllowed(action string) bool {
	if uiConsentActive() {
		return true
	}
	if currentAV == nil || !currentAV.permitted() {
		message("CustomAV", tr("Операция недоступна до полной проверки без блокирующих находок.\n\n")+avCaption(), 0x30)
		return false
	}
	if currentAV.ReviewSignal > 0 {
		return message(tr("CustomAV — ручная проверка"), tr("Есть предупреждения CustomAV. Они не доказывают заражение, но требуют проверки.\n\nОперация: ")+action+tr(". Продолжить?"), 0x134) == 6
	}
	return true
}
func showAVReport() {
	if currentAV != nil {
		message(tr("Отчёт CustomAV"), currentAV.summary(), 0x40)
	}
}
func saveAVReport() {
	if currentAV == nil {
		return
	}
	p := fileDialog(true, false, tr("Отчёт JSON|*.json||"), tr("Сохранить полный отчёт CustomAV"), filepath.Join(filepath.Dir(currentPath), "Fawusk-CustomAV-report.json"), "json")
	if len(p) == 0 {
		return
	}
	b, e := json.MarshalIndent(currentAV, "", "  ")
	if e != nil {
		message(tr("Отчёт"), e.Error(), 0x10)
		return
	}
	f, e := os.OpenFile(p[0], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e == nil {
		_, e = f.Write(b)
		ce := f.Close()
		if e == nil {
			e = ce
		}
	}
	if e != nil {
		message(tr("Отчёт"), e.Error(), 0x10)
	} else {
		status(tr("Полный JSON-отчёт сохранён"))
	}
}

var cachedAV *avResult
var cachedAVComplete bool
var cachedAVCount int
var cachedEntryStates map[string]string

func avEntryColor(name string) (uint32, bool) {
	if currentKind != "archive" || currentAV == nil {
		return 0, false
	}
	if cachedAV != currentAV || cachedAVComplete != currentAV.Complete || cachedAVCount != len(currentAV.Files) {
		cachedEntryStates = buildEntryStates(currentAV.Files, currentAV.Complete)
		cachedAV = currentAV
		cachedAVComplete = currentAV.Complete
		cachedAVCount = len(currentAV.Files)
	}
	state := cachedEntryStates[name]
	colors := map[string]uint32{"clear": 0x00446824, "review": 0x001F5278, "test": 0x001F5278, "incomplete": 0x00665E55, "blocked": 0x0025259C}
	c, ok := colors[state]
	return c, ok
}
func securityStatic(dc uintptr) uintptr {
	// The text is drawn transparently over the rounded card painted by the
	// main window (drawMainBackground); returning the hollow stock brush keeps
	// the static from erasing that card.
	fg, _ := securityColors()
	proc(gdi, "SetBkMode").Call(dc, 2)
	proc(gdi, "SetTextColor").Call(dc, uintptr(fg))
	hollow, _, _ := proc(gdi, "GetStockObject").Call(5)
	return hollow
}
func paintTriangle(dc uintptr, pts []point, c uint32) {
	brush := iconBrush(c)
	old, _, _ := proc(gdi, "SelectObject").Call(dc, brush)
	pen, _, _ := proc(gdi, "GetStockObject").Call(8)
	oldpen, _, _ := proc(gdi, "SelectObject").Call(dc, pen)
	proc(gdi, "Polygon").Call(dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	proc(gdi, "SelectObject").Call(dc, oldpen)
	proc(gdi, "SelectObject").Call(dc, old)
}

func uiConsentActive() bool {
	return currentConsent != nil && currentAV != nil && consentPermits(context.WithValue(context.Background(), avConsentKey{}, *currentConsent), *currentAV)
}
func uiActionPermitted() bool {
	return currentAV != nil && (currentAV.permitted() || uiConsentActive())
}
func allowRisk() {
	if currentAV == nil || !currentAV.overridePossible() {
		return
	}
	if uiConsentActive() {
		currentConsent = nil
		currentAV.UserOverride = false
		currentAV.OverrideAt = ""
		refresh()
		return
	}
	answer := message(tr("Fawusk — открыть на свой риск?"), tr(`CustomAV предупредил о подозрениях или неполной проверке. Файлы могут быть опасны.

Разрешение действует только для этого архива в текущем окне. Предупреждение останется в отчёте. Проверки путей, лимитов, шифрования, целостности и запрет прямого запуска программ не отключаются.

Продолжить на свой страх и риск?`), 0x134)
	if answer != 6 {
		return
	}
	c := riskConsent(*currentAV)
	currentConsent = &c
	currentAV.UserOverride = true
	currentAV.OverrideAt = c.At
	refresh()
	status(tr("Разрешение риска активно только для текущего SHA-256 архива"))
}
