package main

import (
	"math"
	"path/filepath"
	"testing"
)

func TestWorkProgressPercentBeta2(t *testing.T) {
	tests := []struct {
		name string
		p    workProgress
		want int
		ok   bool
	}{
		{"unknown", workProgress{Done: 1}, 0, false},
		{"negative total", workProgress{Done: 1, Total: -1}, 0, false},
		{"not started", workProgress{Done: -1, Total: 10}, 0, true},
		{"quarter", workProgress{Done: 1, Total: 4}, 25, true},
		{"complete", workProgress{Done: 4, Total: 4}, 100, true},
		{"over complete", workProgress{Done: 5, Total: 4}, 100, true},
		{"large values", workProgress{Done: math.MaxInt64 / 2, Total: math.MaxInt64}, 50, true},
		{"large almost complete", workProgress{Done: math.MaxInt64 - 1, Total: math.MaxInt64}, 99, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := workProgressPercent(tc.p)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("workProgressPercent(%+v) = %d, %v; want %d, %v", tc.p, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestWindowsUnpackFolderNameBeta2(t *testing.T) {
	tests := map[string]string{
		"archive.faw":      "archive-unpacked",
		"archive.faw.001":  "archive-unpacked",
		"archive.FAW.0002": "archive-unpacked",
		"archive.tar.gz":   "archive.tar-unpacked",
		"plain":            "plain-unpacked",
	}
	for name, want := range tests {
		if got := windowsUnpackFolderName(filepath.Join("C:\\incoming", name)); got != want {
			t.Fatalf("windowsUnpackFolderName(%q) = %q, want %q", name, got, want)
		}
	}
}
