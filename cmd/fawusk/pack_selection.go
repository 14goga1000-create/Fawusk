package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// No selected rows means pack the current path, preserving the previous workflow.
func packInputs(current, kind string, entries []archiveEntry, selected []int) []string {
	if kind != "dir" && kind != "file" {
		return nil
	}
	if kind == "dir" {
		var inputs []string
		seen := map[string]bool{}
		for _, i := range selected {
			if i >= 0 && i < len(entries) && !seen[entries[i].Name] {
				inputs = append(inputs, entries[i].Name)
				seen[entries[i].Name] = true
			}
		}
		if len(inputs) > 0 {
			return inputs
		}
	}
	return []string{current}
}
func packOutputName(inputs []string, current, ext string) string {
	source := current
	if len(inputs) == 1 {
		source = inputs[0]
	}
	base := filepath.Base(source)
	// A folder with a dot in its name must keep that name.
	if len(inputs) == 1 {
		// Files use a base name without extension, folders preserve their full name.
		if info, err := os.Lstat(source); err == nil && !info.IsDir() {
			if trimmed := strings.TrimSuffix(base, filepath.Ext(base)); trimmed != "" {
				base = trimmed
			}
		}
	}
	if base == "." || base == string(filepath.Separator) || strings.Contains(base, ":") {
		base = "Fawusk-archive"
	}
	parent := filepath.Dir(source)
	if len(inputs) > 1 {
		parent = filepath.Dir(current)
	}
	return filepath.Join(parent, base+"."+ext)
}

// The choice is per operation, not stored as antivirus consent. The archive
// will be scanned independently when it is later opened or extracted.
func packWithScanChoice(ctx context.Context, inputs []string, output, format string, level int, scan bool, progress report) (*avResult, error) {
	if !scan {
		return nil, pack(ctx, inputs, output, format, level, progress)
	}
	r, err := securePack(ctx, inputs, output, format, level, progress)
	return &r, err
}
