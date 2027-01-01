package main

import "strconv"

func showWeakPCOfferIfNeeded() {
	if mainWindow == 0 || busy || modalWindowOpen() {
		return
	}
	cur := currentSettings()
	if cur.WeakPC || cur.WeakPrompted {
		return
	}
	weak, cores, ram := detectWeakHardware()
	if !weak {
		return
	}
	cur.WeakPrompted = true
	_ = commitSettings(cur)
	detail := tr("Обнаружен слабый ПК") + ": " + strconv.Itoa(cores) + " CPU"
	if ram > 0 {
		detail += ", " + strconv.Itoa(ram) + " MiB RAM"
	}
	body := detail + "\n\n" + tr("Включить режим слабого ПК? Он убирает сложные иконки и анимации, снижает нагрузку на CPU и память.")
	res := message(tr("Режим слабого ПК"), body, 0x4|0x20)
	if res == 6 {
		cur.WeakPC = true
		_ = commitSettings(cur)
		proc(user, "InvalidateRect").Call(mainWindow, 0, 1)
	}
}
