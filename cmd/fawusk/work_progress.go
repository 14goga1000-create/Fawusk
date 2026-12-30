package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type workProgress struct {
	Phase            string
	Done, Total      int64
	Started, Updated time.Time
}
type workProgressKey struct{}
type workReadPhaseKey struct{}
type workProgressObserver func(workProgress)

func emitWorkProgress(ctx context.Context, phase string, done, total int64) {
	if phase == "read" {
		if override, ok := ctx.Value(workReadPhaseKey{}).(string); ok {
			phase = override
		}
	}
	if fn, ok := ctx.Value(workProgressKey{}).(workProgressObserver); ok {
		fn(workProgress{Phase: phase, Done: done, Total: total, Updated: time.Now()})
	}
}
func progressPhase(label string) string {
	if strings.HasPrefix(label, tr("Упаковка: ")) {
		return "pack"
	}
	return "read"
}
func durationText(d time.Duration) string {
	seconds := int(max(0, d.Seconds()))
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}
func workProgressText(p workProgress, now time.Time) string {
	phase := map[string]string{"pack": tr("Сжатие"), "read": tr("Чтение и проверка"), "prepare": tr("Подготовка"), "save": tr("Сохранение"), "scan": tr("Проверка CustomAV")}[p.Phase]
	if phase == "" {
		phase = tr("Обработка")
	}
	elapsed := time.Duration(0)
	if !p.Started.IsZero() {
		elapsed = now.Sub(p.Started)
	}
	s := phase + " · " + durationText(elapsed)
	if p.Total > 0 {
		s += " · " + formatBytes(uint64(max(0, p.Done))) + " / " + formatBytes(uint64(p.Total))
	}
	// Rate is the measured stage average, not estimated from a percentage.
	// Only show an estimate for a measurable stage after a stable sample.
	if elapsed >= 600*time.Millisecond && p.Done >= 256<<10 && p.Total > p.Done && !p.Updated.IsZero() && now.Sub(p.Updated) < 2*time.Second {
		rate := float64(p.Done) / elapsed.Seconds()
		eta := time.Duration(float64(p.Total-p.Done) / rate * float64(time.Second))
		s += " · " + formatBytes(uint64(rate)) + tr("/с") + " · " + tr("осталось ~") + durationText(eta)
	}
	return s
}
