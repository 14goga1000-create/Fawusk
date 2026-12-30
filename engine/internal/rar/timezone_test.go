package rar

import (
	"testing"
	"time"
)

func TestParseDosTimeIndependentOfLocal(t *testing.T) {
	old := time.Local
	defer func() { time.Local = old }()
	dos := uint32((2020-1980)<<25 | int(time.July)<<21 | 20<<16 | 12<<11 | 34<<5 | 56/2)
	base := parseDosTime(dos)
	time.Local = time.FixedZone("plus9", 9*3600)
	got := parseDosTime(dos)
	if !base.Equal(got) || base.Location() != time.UTC {
		t.Fatalf("parseDosTime depends on local timezone: %v vs %v", base, got)
	}
}
