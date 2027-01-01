package main

import "testing"

func TestV12ParseStableUpdateVersions(t *testing.T) {
	cases := []struct {
		in       string
		maj, min int
		ok       bool
		label    string
	}{
		{"v1.0", 3001, 0, true, "1.0"},
		{"v1.1", 3001, 1, true, "1.1"},
		{"1.2", 3001, 2, true, "1.2"},
		{"1010.0", 1010, 0, true, "Beta 10"},
		{"0.16", 0, 16, true, "alpha 0.16"},
		{"v1.0.0", 0, 0, false, ""},
	}
	for _, c := range cases {
		maj, min, ok := parseUpdateVersion(c.in)
		if ok != c.ok || (ok && (maj != c.maj || min != c.min)) {
			t.Fatalf("parseUpdateVersion(%q) = %d,%d,%v want %d,%d,%v", c.in, maj, min, ok, c.maj, c.min, c.ok)
		}
		if ok {
			if got := formatUpdateLabel(maj, min); got != c.label {
				t.Fatalf("formatUpdateLabel(%d,%d)=%q want %q", maj, min, got, c.label)
			}
		}
	}
	if !versionNewer(3001, 0, 2001, 0) || !versionNewer(3001, 1, 3001, 0) {
		t.Fatal("stable ordering broken")
	}
}

func TestV12StableSnoozeKey(t *testing.T) {
	if got := updateSnoozeKey(updateInfo{Major: 3001, Minor: 1, Label: "1.1"}); got != "1.1" {
		t.Fatalf("label key=%q", got)
	}
	if got := updateSnoozeKey(updateInfo{Major: 3001, Minor: 2}); got != "1.2" {
		t.Fatalf("normalized stable key=%q", got)
	}
	maj, min, ok := parseUpdateVersion("1.2")
	if !ok || maj != 3001 || min != 2 {
		t.Fatalf("parse 1.2 = %d,%d,%v", maj, min, ok)
	}
}
