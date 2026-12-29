package faw5

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestFaw5ExtractLimits(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	mt := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	writeTestFile(t, src, "a.txt", []byte("hello limit"), 0644, mt)
	writeTestFile(t, src, "sub/b.bin", testData(10000), 0644, mt)
	var buf bytes.Buffer
	if _, err := Pack(&buf, []string{src}, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	a := openBytes(t, buf.Bytes(), OpenOptions{})
	cases := []struct {
		name string
		lim  ExtractLimits
	}{
		{"files", ExtractLimits{MaxFiles: 1}},
		{"total", ExtractLimits{MaxTotalBytes: 1000}},
		{"entry", ExtractLimits{MaxEntryBytes: 1000}},
		{"depth", ExtractLimits{MaxDepth: 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := a.ExtractTo(filepath.Join(t.TempDir(), "out"), ExtractOptions{Limits: tc.lim})
			if !errors.Is(err, ErrLimit) {
				t.Fatalf("ExtractTo error = %v, want ErrLimit", err)
			}
		})
	}
	dst := filepath.Join(t.TempDir(), "ok")
	if err := a.ExtractTo(dst, ExtractOptions{Limits: ExtractLimits{MaxFiles: 100, MaxTotalBytes: 1 << 20, MaxEntryBytes: 1 << 19, MaxDepth: 10}}); err != nil {
		t.Fatalf("ExtractTo under limits: %v", err)
	}
}
