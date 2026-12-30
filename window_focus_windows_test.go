package main

import "testing"

func TestCenteredOnWorkArea(t *testing.T) {
	wa := workAreaRect()
	if wa.Right <= wa.Left || wa.Bottom <= wa.Top {
		t.Fatalf("invalid work area: %+v", wa)
	}
	w, h := int32(440), int32(210)
	x, y := centeredOnWorkArea(w, h)
	if x < wa.Left || y < wa.Top {
		t.Fatalf("dialog at %d,%d outside work area %+v", x, y, wa)
	}
	wantX := wa.Left + (wa.Right-wa.Left-w)/2
	wantY := wa.Top + (wa.Bottom-wa.Top-h)/2
	if wantX < wa.Left {
		wantX = wa.Left
	}
	if wantY < wa.Top {
		wantY = wa.Top
	}
	if x != wantX || y != wantY {
		t.Fatalf("centered = %d,%d, want %d,%d", x, y, wantX, wantY)
	}
	forceForegroundWindow(0)
}
