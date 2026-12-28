package main

import (
	"context"
	"sync"
	"time"
)

var webWork struct {
	mu      sync.Mutex
	p       workProgress
	activeN int
}

// withWebWorkProgress attaches a thread-safe progress observer for the web UI.
// The HTTP API is token-protected and loopback-only; /api/progress returns the
// latest snapshot while /api/pack, /api/unpack or /api/open is running.
func withWebWorkProgress(ctx context.Context) context.Context {
	now := time.Now()
	webWork.mu.Lock()
	webWork.p = workProgress{Phase: "prepare", Started: now, Updated: now}
	webWork.activeN++
	webWork.mu.Unlock()
	return context.WithValue(ctx, workProgressKey{}, workProgressObserver(func(p workProgress) {
		webWork.mu.Lock()
		if p.Phase == webWork.p.Phase && p.Done >= webWork.p.Done {
			p.Started = webWork.p.Started
		} else {
			p.Started = p.Updated
		}
		if p.Started.IsZero() {
			p.Started = time.Now()
		}
		p.Updated = time.Now()
		webWork.p = p
		webWork.mu.Unlock()
	}))
}

func endWebWorkProgress() {
	webWork.mu.Lock()
	if webWork.activeN > 0 {
		webWork.activeN--
	}
	webWork.mu.Unlock()
}

func webWorkProgressSnapshot() map[string]any {
	webWork.mu.Lock()
	defer webWork.mu.Unlock()
	if webWork.activeN <= 0 {
		return map[string]any{"ok": true, "active": false}
	}
	p := webWork.p
	now := time.Now()
	percent := 0.0
	if p.Total > 0 {
		percent = float64(p.Done) * 100 / float64(p.Total)
		if percent < 0 {
			percent = 0
		}
		if percent > 100 {
			percent = 100
		}
	}
	elapsed := int64(0)
	if !p.Started.IsZero() {
		elapsed = now.Sub(p.Started).Milliseconds()
	}
	return map[string]any{
		"ok":         true,
		"active":     true,
		"phase":      p.Phase,
		"percent":    percent,
		"done":       p.Done,
		"total":      p.Total,
		"elapsed_ms": elapsed,
		"text":       workProgressText(p, now),
	}
}
