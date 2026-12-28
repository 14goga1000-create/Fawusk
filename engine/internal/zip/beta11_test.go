package zip

import (
	"testing"
	"time"
)

func TestBeta11DosTimeInvalidDates(t *testing.T) {
	date := func(y int, m time.Month, d int) uint16 {
		return uint16(d | int(m)<<5 | (y-1980)<<9)
	}
	tm := uint16(12<<11 | 34<<5 | 10) // 12:34:20
	for _, dateVal := range []uint16{
		date(2024, 2, 31),
		date(2023, 2, 29),
		date(2024, 4, 31),
		date(2024, 6, 31),
	} {
		if got := dosTimeToTime(dateVal, tm); !got.IsZero() {
			t.Fatalf("dosTimeToTime(%#04x) = %v, want zero", dateVal, got)
		}
	}
	want := time.Date(2024, 2, 29, 12, 34, 20, 0, time.UTC)
	if got := dosTimeToTime(date(2024, 2, 29), tm); !got.Equal(want) {
		t.Fatalf("valid leap day = %v, want %v", got, want)
	}
}
