package main

import (
	"context"
	"testing"
	"time"
)

func resetWebWorkForTest() {
	webWork.mu.Lock()
	webWork.items = nil
	webWork.latestID = ""
	webWork.mu.Unlock()
}

func TestWebWorkProgressSnapshot(t *testing.T) {
	resetWebWorkForTest()
	ctx := withWebWorkProgress(context.Background())
	id := webWorkContextID(ctx)
	if s := webWorkProgressSnapshot(); s["active"] != true {
		t.Fatalf("progress should be active after start: %v", s)
	}
	emitWorkProgress(ctx, "pack", 512, 1024)
	s := webWorkProgressSnapshotID(id)
	if s["active"] != true || s["phase"] != "pack" || s["done"] != int64(512) || s["total"] != int64(1024) {
		t.Fatalf("unexpected snapshot: %v", s)
	}
	if p, _ := s["percent"].(float64); p < 49 || p > 51 {
		t.Fatalf("percent = %v, want ~50", s["percent"])
	}
	if txt, _ := s["text"].(string); txt == "" {
		t.Fatalf("missing progress text")
	}
	endWebWorkProgressID(id)
	if s := webWorkProgressSnapshotID(id); s["active"] != false {
		t.Fatalf("progress should be inactive after end: %v", s)
	}
	// Progress emitted after end must not reactivate the snapshot.
	emitWorkProgress(ctx, "pack", 1024, 1024)
	if s := webWorkProgressSnapshotID(id); s["active"] != false {
		t.Fatalf("stale progress leaked after end: %v", s)
	}
}

func TestWebWorkProgressConcurrentIsolation(t *testing.T) {
	resetWebWorkForTest()
	ctxA := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, "web-operation-a"))
	ctxB := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, "web-operation-b"))
	emitWorkProgress(ctxA, "pack", 25, 100)
	emitWorkProgress(ctxB, "read", 700, 1000)

	a := webWorkProgressSnapshotID("web-operation-a")
	b := webWorkProgressSnapshotID("web-operation-b")
	if a["phase"] != "pack" || a["done"] != int64(25) || b["phase"] != "read" || b["done"] != int64(700) {
		t.Fatalf("concurrent progress crossed operations: a=%#v b=%#v", a, b)
	}
	endWebWorkProgressID("web-operation-b")
	if webWorkProgressSnapshotID("web-operation-b")["active"] != false {
		t.Fatal("ended operation B is still active")
	}
	if webWorkProgressSnapshotID("web-operation-a")["active"] != true {
		t.Fatal("ending operation B stopped operation A")
	}
	endWebWorkProgressID("web-operation-a")
}

func TestWebWorkProgressReusedIDDoesNotCrossGenerations(t *testing.T) {
	resetWebWorkForTest()
	base := context.WithValue(context.Background(), webWorkIDKey{}, "web-reused-operation")
	oldCtx := withWebWorkProgress(base)
	emitWorkProgress(oldCtx, "pack", 10, 100)
	newCtx := withWebWorkProgress(base)
	emitWorkProgress(newCtx, "read", 40, 100)

	// Late progress and completion from the old request must not modify or end
	// the newer request that reused the same public operation ID.
	emitWorkProgress(oldCtx, "pack", 90, 100)
	endWebWorkProgressContext(oldCtx)
	s := webWorkProgressSnapshotID("web-reused-operation")
	if s["active"] != true || s["phase"] != "read" || s["done"] != int64(40) {
		t.Fatalf("old generation changed new progress: %#v", s)
	}
	endWebWorkProgressContext(newCtx)
	if s := webWorkProgressSnapshotID("web-reused-operation"); s["active"] != false {
		t.Fatalf("new generation did not end: %#v", s)
	}
}

func TestWebWorkProgressRateAndETA(t *testing.T) {
	resetWebWorkForTest()
	ctx := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, "web-rate-test"))
	emitWorkProgress(ctx, "pack", 1<<20, 4<<20)
	webWork.mu.Lock()
	state := webWork.items["web-rate-test"]
	state.p.Started = time.Now().Add(-2 * time.Second)
	state.p.Updated = time.Now()
	webWork.items["web-rate-test"] = state
	webWork.mu.Unlock()
	s := webWorkProgressSnapshotID("web-rate-test")
	if rate, ok := s["rate_bps"].(float64); !ok || rate < 400<<10 || rate > 700<<10 {
		t.Fatalf("unexpected measured rate: %#v", s)
	}
	if eta, ok := s["eta_ms"].(int64); !ok || eta < 4000 || eta > 8000 {
		t.Fatalf("unexpected ETA: %#v", s)
	}
	endWebWorkProgressID("web-rate-test")
}

func TestWebWorkProgressStalledHidesETA(t *testing.T) {
	resetWebWorkForTest()
	ctx := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, "web-stalled-test"))
	emitWorkProgress(ctx, "pack", 1<<20, 4<<20)
	webWork.mu.Lock()
	state := webWork.items["web-stalled-test"]
	state.p.Started = time.Now().Add(-5 * time.Second)
	state.p.Updated = time.Now().Add(-3 * time.Second)
	webWork.items["web-stalled-test"] = state
	webWork.mu.Unlock()
	s := webWorkProgressSnapshotID("web-stalled-test")
	if s["stalled"] != true || s["eta_ms"] != int64(-1) {
		t.Fatalf("stalled progress exposed a live ETA: %#v", s)
	}
	endWebWorkProgressContext(ctx)
}

func TestWebWorkProgressStalledBeforeFirstByte(t *testing.T) {
	resetWebWorkForTest()
	ctx := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, "web-zero-stalled"))
	webWork.mu.Lock()
	state := webWork.items["web-zero-stalled"]
	state.p.Updated = time.Now().Add(-3 * time.Second)
	webWork.items["web-zero-stalled"] = state
	webWork.mu.Unlock()
	s := webWorkProgressSnapshotID("web-zero-stalled")
	if s["stalled"] != true || s["done"] != int64(0) || s["eta_ms"] != int64(-1) {
		t.Fatalf("zero-byte stall was not reported: %#v", s)
	}
	endWebWorkProgressContext(ctx)
}

func TestWebWorkProgressMapIsBounded(t *testing.T) {
	resetWebWorkForTest()
	contexts := make([]context.Context, 0, webWorkMaxItems+1)
	for i := 0; i < webWorkMaxItems+1; i++ {
		id := "web-bounded-operation-" + uintToString(uint64(i))
		contexts = append(contexts, withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, id)))
	}
	webWork.mu.Lock()
	count := len(webWork.items)
	webWork.mu.Unlock()
	if count != webWorkMaxItems {
		t.Fatalf("progress map size = %d, want hard cap %d", count, webWorkMaxItems)
	}
	if s := webWorkProgressSnapshotID("web-bounded-operation-64"); s["active"] != false {
		t.Fatalf("operation above the cap unexpectedly received a snapshot: %#v", s)
	}
	if s := webWorkProgressSnapshotID("web-bounded-operation-0"); s["active"] != true {
		t.Fatalf("existing active operation was evicted: %#v", s)
	}
	for _, ctx := range contexts {
		endWebWorkProgressContext(ctx)
	}
}

func TestWebWorkProgressPrunesCompletedBeforeDroppingNew(t *testing.T) {
	resetWebWorkForTest()
	for i := 0; i < webWorkMaxItems; i++ {
		id := "web-prune-operation-" + uintToString(uint64(i))
		ctx := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, id))
		if i == 0 {
			endWebWorkProgressContext(ctx)
		}
	}
	newID := "web-prune-operation-new"
	ctx := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, newID))
	if s := webWorkProgressSnapshotID(newID); s["active"] != true {
		t.Fatalf("new operation was not tracked after completed snapshot pruning: %#v", s)
	}
	endWebWorkProgressContext(ctx)
}
