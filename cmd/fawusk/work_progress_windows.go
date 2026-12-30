package main

import (
	"context"
	"strings"
	"time"
)

const workTimer = 0x9002

var activeWorkProgress workProgress
var activeWorkText string
var workTotalStarted time.Time

func startUIWork(ctx context.Context, phase string) context.Context {
	now := time.Now()
	workTotalStarted = now
	mu.Lock()
	activeWorkProgress = workProgress{Phase: phase, Started: now}
	activeWorkText = tr("Подготовка…")
	mu.Unlock()
	send.Call(controls[idProgress], 0x402, 0, 0)
	proc(user, "SetTimer").Call(mainWindow, workTimer, 500, 0)
	return context.WithValue(ctx, workProgressKey{}, workProgressObserver(func(p workProgress) {
		mu.Lock()
		if p.Phase == activeWorkProgress.Phase && p.Done >= activeWorkProgress.Done {
			p.Started = activeWorkProgress.Started
		} else {
			p.Started = p.Updated
		}
		activeWorkProgress = p
		mu.Unlock()
	}))
}

func workProgressPercent(p workProgress) (int, bool) {
	if p.Total <= 0 {
		return 0, false
	}
	if p.Done <= 0 {
		return 0, true
	}
	if p.Done >= p.Total {
		return 100, true
	}
	// Floating-point arithmetic avoids overflowing when Total is close to
	// MaxInt64. A progress bar does not need sub-percent precision.
	percent := int(float64(p.Done) * 100 / float64(p.Total))
	if percent < 0 {
		percent = 0
	} else if percent >= 100 {
		// Done is known to be smaller than Total here. float64 rounds large,
		// adjacent int64 values to the same number, so never claim completion
		// before the operation reports it explicitly.
		percent = 99
	}
	return percent, true
}

func displayUIWork() {
	if !busy {
		return
	}
	mu.Lock()
	p, text := activeWorkProgress, activeWorkText
	mu.Unlock()
	// Avoid claiming extraction speed for security scanning and vice versa.
	if taskKind == "scan" && p.Phase == "read" {
		p.Phase = "scan"
	}
	if percent, ok := workProgressPercent(p); ok {
		send.Call(controls[idProgress], 0x402, uintptr(percent), 0)
	}
	if p.Started.IsZero() {
		status(text)
		return
	}
	short := avShort(text, 82)
	status(strings.TrimSpace(short) + "\n" + workProgressText(p, time.Now()))
}
