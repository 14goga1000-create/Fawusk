package main

import (
	"context"
	"testing"
)

func TestWebWorkProgressSnapshot(t *testing.T) {
	ctx := withWebWorkProgress(context.Background())
	if s := webWorkProgressSnapshot(); s["active"] != true {
		t.Fatalf("progress should be active after start: %v", s)
	}
	emitWorkProgress(ctx, "pack", 512, 1024)
	s := webWorkProgressSnapshot()
	if s["active"] != true || s["phase"] != "pack" || s["done"] != int64(512) || s["total"] != int64(1024) {
		t.Fatalf("unexpected snapshot: %v", s)
	}
	if p, _ := s["percent"].(float64); p < 49 || p > 51 {
		t.Fatalf("percent = %v, want ~50", s["percent"])
	}
	if txt, _ := s["text"].(string); txt == "" {
		t.Fatalf("missing progress text")
	}
	endWebWorkProgress()
	if s := webWorkProgressSnapshot(); s["active"] != false {
		t.Fatalf("progress should be inactive after end: %v", s)
	}
	// Progress emitted after end must not reactivate the snapshot.
	emitWorkProgress(ctx, "pack", 1024, 1024)
	if s := webWorkProgressSnapshot(); s["active"] != false {
		t.Fatalf("stale progress leaked after end: %v", s)
	}
}
