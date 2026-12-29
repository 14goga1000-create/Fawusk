//go:build windows

package main

import "testing"

func TestZoneBeta11FormatChoicesComplete(t *testing.T) {
	want := []string{"faw5", "faw4", "faw4-zstd", "faw4-lzma2", "faw3", "faw2", "faw1", "zip"}
	if len(archiveFormatChoices) != len(want) {
		t.Fatalf("format choices: got %d want %d", len(archiveFormatChoices), len(want))
	}
	for i, code := range want {
		if archiveFormatChoices[i].code != code {
			t.Fatalf("format %d: got %q want %q", i, archiveFormatChoices[i].code, code)
		}
	}
	labels := archiveFormatLabels()
	if len(labels) != len(archiveFormatChoices) {
		t.Fatalf("labels: got %d want %d", len(labels), len(archiveFormatChoices))
	}
	for i, c := range archiveFormatChoices {
		if labels[i] == "" || labels[i] != tr(c.key) {
			t.Fatalf("label %d mismatch: %q", i, labels[i])
		}
		en, ok := englishText[c.key]
		if !ok || en == "" {
			t.Fatalf("format label %q has no English translation", c.key)
		}
	}
}
