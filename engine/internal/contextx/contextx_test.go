package contextx

import (
	"testing"
	"time"
)

func TestContextXParity(t *testing.T) {
	ctx := Background()
	if ctx.Err() != nil || ctx.Done() != nil {
		t.Fatalf("background should be empty")
	}
	c, cancel := WithCancel(ctx)
	cancel()
	if c.Err() != Canceled {
		t.Fatalf("cancel err = %v", c.Err())
	}
	tm, tcancel := WithTimeout(ctx, time.Nanosecond)
	defer tcancel()
	<-tm.Done()
	if tm.Err() == nil {
		t.Fatalf("timeout context should be done")
	}
}
