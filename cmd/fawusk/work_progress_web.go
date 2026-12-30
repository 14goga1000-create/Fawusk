package main

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type webWorkState struct {
	p       workProgress
	active  bool
	started time.Time
	token   uint64
}

const webWorkMaxItems = 64

var webWork struct {
	mu       sync.Mutex
	items    map[string]webWorkState
	latestID string
	seq      atomic.Uint64
}

type webWorkIDKey struct{}
type webWorkTokenKey struct{}

func validWebWorkID(id string) bool {
	if len(id) < 8 || len(id) > 80 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

func webWorkIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(webWorkIDKey{}).(string); ok && validWebWorkID(id) {
		return id
	}
	return "server-" + time.Now().UTC().Format("20060102T150405.000000000") + "-" + strings.TrimSpace(uintToString(webWork.seq.Add(1)))
}

func uintToString(v uint64) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

// withWebWorkProgress tracks one browser operation independently. The ID is
// random on the client and contains no paths, passwords or archive metadata.
func withWebWorkProgress(ctx context.Context) context.Context {
	id := webWorkIDFromContext(ctx)
	now := time.Now()
	token := webWork.seq.Add(1)
	webWork.mu.Lock()
	if webWork.items == nil {
		webWork.items = make(map[string]webWorkState)
	}
	// Operation IDs are supplied by the browser and therefore untrusted. Keep
	// completed snapshots only while there is room, and never let many
	// concurrent requests grow this process-wide map without a bound. A request
	// above the cap still runs normally; it simply has no pollable progress
	// snapshot until one of the tracked requests ends.
	if _, replacing := webWork.items[id]; !replacing && len(webWork.items) >= webWorkMaxItems {
		pruneInactiveWebWorkLocked(webWorkMaxItems - 1)
		if len(webWork.items) >= webWorkMaxItems {
			webWork.mu.Unlock()
			ctx = context.WithValue(ctx, webWorkIDKey{}, id)
			return context.WithValue(ctx, webWorkTokenKey{}, token)
		}
	}
	webWork.items[id] = webWorkState{
		p:       workProgress{Phase: "prepare", Started: now, Updated: now},
		active:  true,
		started: now,
		token:   token,
	}
	webWork.latestID = id
	webWork.mu.Unlock()
	ctx = context.WithValue(ctx, webWorkIDKey{}, id)
	ctx = context.WithValue(ctx, webWorkTokenKey{}, token)
	return context.WithValue(ctx, workProgressKey{}, workProgressObserver(func(p workProgress) {
		webWork.mu.Lock()
		state, ok := webWork.items[id]
		if !ok || !state.active || state.token != token {
			webWork.mu.Unlock()
			return
		}
		if p.Phase == state.p.Phase && p.Done >= state.p.Done {
			p.Started = state.p.Started
		} else {
			p.Started = p.Updated
		}
		if p.Started.IsZero() {
			p.Started = time.Now()
		}
		p.Updated = time.Now()
		state.p = p
		webWork.items[id] = state
		webWork.mu.Unlock()
	}))
}

func webWorkContextID(ctx context.Context) string {
	id, _ := ctx.Value(webWorkIDKey{}).(string)
	return id
}

func endWebWorkProgressContext(ctx context.Context) {
	id, _ := ctx.Value(webWorkIDKey{}).(string)
	token, _ := ctx.Value(webWorkTokenKey{}).(uint64)
	endWebWorkProgressToken(id, token)
}

func endWebWorkProgress() {
	endWebWorkProgressID("")
}

func endWebWorkProgressID(id string) {
	endWebWorkProgressToken(id, 0)
}

func endWebWorkProgressToken(id string, token uint64) {
	webWork.mu.Lock()
	defer webWork.mu.Unlock()
	if webWork.items == nil {
		return
	}
	if id == "" {
		id = latestActiveWebWorkIDLocked()
	}
	state, ok := webWork.items[id]
	if !ok {
		return
	}
	if token != 0 && state.token != token {
		return
	}
	state.active = false
	webWork.items[id] = state
	if len(webWork.items) > webWorkMaxItems {
		pruneInactiveWebWorkLocked(48)
	}
}

func pruneInactiveWebWorkLocked(limit int) {
	for key, item := range webWork.items {
		if !item.active {
			delete(webWork.items, key)
		}
		if len(webWork.items) <= limit {
			return
		}
	}
}

func webWorkProgressSnapshot() map[string]any {
	return webWorkProgressSnapshotID("")
}

func webWorkProgressSnapshotID(id string) map[string]any {
	webWork.mu.Lock()
	defer webWork.mu.Unlock()
	if id == "" {
		id = latestActiveWebWorkIDLocked()
	}
	state, ok := webWork.items[id]
	if !ok || !state.active {
		return map[string]any{"ok": true, "active": false, "operation_id": id}
	}
	p := state.p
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
	elapsed := now.Sub(state.started).Milliseconds()
	stageElapsed := int64(0)
	if !p.Started.IsZero() {
		stageElapsed = now.Sub(p.Started).Milliseconds()
	}
	// A job can stall before it processes its first byte (for example while an
	// input file or volume is being opened). Do not require Done > 0 here or the
	// browser would show an ordinary waiting state forever for that case.
	stalled := !p.Updated.IsZero() && now.Sub(p.Updated) >= 2*time.Second
	rate := float64(0)
	eta := int64(-1)
	if stageElapsed >= 600 && p.Done >= 256<<10 && p.Total > 0 {
		rate = float64(p.Done) / (float64(stageElapsed) / 1000)
		if rate > 0 && p.Total > p.Done && !stalled {
			eta = int64(float64(p.Total-p.Done) / rate * 1000)
		}
	}
	return map[string]any{
		"ok":               true,
		"active":           true,
		"operation_id":     id,
		"phase":            p.Phase,
		"percent":          percent,
		"done":             p.Done,
		"total":            p.Total,
		"elapsed_ms":       elapsed,
		"stage_elapsed_ms": stageElapsed,
		"rate_bps":         rate,
		"eta_ms":           eta,
		"stalled":          stalled,
		"updated_ms":       p.Updated.UnixMilli(),
		"text":             workProgressText(p, now),
	}
}

func latestActiveWebWorkIDLocked() string {
	var id string
	var newest time.Time
	for key, state := range webWork.items {
		if state.active && (id == "" || state.started.After(newest)) {
			id = key
			newest = state.started
		}
	}
	return id
}
