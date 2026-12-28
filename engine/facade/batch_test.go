package facade

import (
	"context"
	"testing"
)

func TestVerifyBatchLimitAndCancel(t *testing.T) {
	e := Default()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	r, err := e.VerifyBatch(ctx, []string{"missing.fawarc"}, BatchOptions{Progress: func(BatchProgress) { called = true }})
	if err != context.Canceled || !r.Cancelled || !called {
		t.Fatalf("cancel: r=%+v err=%v progress=%v", r, err, called)
	}

	if r, err := e.VerifyBatch(context.Background(), []string{"a", "b"}, BatchOptions{MaxFiles: 1}); err != ErrInspectLimit || r.Items != nil {
		t.Fatalf("limit: r=%+v err=%v", r, err)
	}
}

func TestVerifyBatchProgressPanic(t *testing.T) {
	e := Default()
	r, err := e.VerifyBatch(context.Background(), []string{"missing"}, BatchOptions{Progress: func(BatchProgress) { panic("callback panic") }})
	if err != nil || r.Failed != 1 || len(r.Items) != 1 {
		t.Fatalf("panic callback changed result: r=%+v err=%v", r, err)
	}
}

func TestVerifyBatchAggregatesErrors(t *testing.T) {
	e := Default()
	r, err := e.VerifyBatch(context.Background(), []string{"missing-one", "missing-two"}, BatchOptions{})
	if err != nil {
		t.Fatalf("VerifyBatch: %v", err)
	}
	if r.Succeeded != 0 || r.Failed != 2 || len(r.Items) != 2 {
		t.Fatalf("unexpected aggregate: %+v", r)
	}
	if r.Items[0].Error == "" || r.Items[1].Error == "" {
		t.Fatalf("missing per-item errors: %+v", r.Items)
	}
}
