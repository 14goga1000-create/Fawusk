package rar

import (
	"testing"
	"time"
)

func TestBeta11ParseR3ExtTimesRemainder(t *testing.T) {
	base := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		n    byte
		data []byte
		want uint32
	}{
		{1, []byte{0x7f}, 0x7f0000},
		{2, []byte{0x02, 0x7f}, 0x7f0200},
		{3, []byte{0x03, 0x02, 0x01}, 0x010203},
	}
	for _, tc := range tests {
		flags := uint16((8 | tc.n)) << 12
		data := append([]byte{byte(flags), byte(flags >> 8)}, tc.data...)
		c := &cursor{b: data}
		b := &blockHeader{modTime: base}
		parseR3ExtTimes(b, c)
		if c.rem() != 0 {
			t.Fatalf("n=%d: consumed %d of %d bytes", tc.n, len(data)-c.rem(), len(data))
		}
		want := base.Add(time.Duration(tc.want) * 100)
		if !b.modTime.Equal(want) {
			t.Fatalf("n=%d: modTime=%v want %v", tc.n, b.modTime, want)
		}
	}
}
