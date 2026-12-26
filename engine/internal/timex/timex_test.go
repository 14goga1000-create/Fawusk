package timex

import (
	"testing"
	"time"
)

func TestTimeXParity(t *testing.T) {
	var now time.Time = Now() // Time alias must keep time.Time ABI
	if now.IsZero() {
		t.Fatalf("Now returned zero time")
	}
	if RFC3339 != time.RFC3339 {
		t.Fatalf("RFC3339 mismatch")
	}
	u := Unix(1700000000, 123456789)
	if u.UTC().Format(RFC3339) != "2023-11-14T22:13:20Z" {
		t.Fatalf("Unix format = %s", u.UTC().Format(RFC3339))
	}
	if d := Since(now); d < 0 {
		t.Fatalf("Since returned negative duration %v", d)
	}
}
