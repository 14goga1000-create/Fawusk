package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWhatsNewSeenStateAndLanguage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAWUSK_CONFIG_DIR", dir)
	if !shouldShowWhatsNew() {
		t.Fatal("fresh config should show what's new")
	}
	if err := markWhatsNewSeen(); err != nil {
		t.Fatal(err)
	}
	if shouldShowWhatsNew() {
		t.Fatal("seen version should not show again")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "whats-new.json"))
	if err != nil || !strings.Contains(string(raw), appVersion) {
		t.Fatalf("state file missing version: %v %q", err, raw)
	}
	if err := os.WriteFile(filepath.Join(dir, "whats-new.json"), []byte(`{"version":"beta 8.1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !shouldShowWhatsNew() {
		t.Fatal("old seen version should show after update")
	}
	if err := os.WriteFile(filepath.Join(dir, "whats-new.json"), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !shouldShowWhatsNew() {
		t.Fatal("broken state should show")
	}
	ruTitle, ruBody := whatsNewNotes(appVersion, "RU")
	enTitle, enBody := whatsNewNotes(appVersion, "EN")
	if ruTitle == enTitle || !strings.Contains(ruTitle, "Beta 10") || !strings.Contains(enTitle, "What's new") {
		t.Fatalf("titles wrong: %q / %q", ruTitle, enTitle)
	}
	if !strings.Contains(ruBody, "Engine 4.4.0") || !strings.Contains(enBody, "Engine 4.4.0") || !strings.Contains(ruBody, "FAW 5") {
		t.Fatalf("bodies missing content")
	}
	_, fallback := whatsNewNotes(appVersion, "")
	if fallback != ruBody {
		t.Fatal("empty language should fall back to Russian")
	}
}
