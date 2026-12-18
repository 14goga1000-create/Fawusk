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
	if p.Started.IsZero() {
		status(text)
		return
	}
	short := avShort(text, 82)
	status(strings.TrimSpace(short) + "\n" + workProgressText(p, time.Now()))
}
