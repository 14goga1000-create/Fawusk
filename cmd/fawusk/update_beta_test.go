package main

import "testing"

func TestUpdateVersionBetaParsing(t *testing.T) {
	cases := []struct {
		in    string
		major int
		minor int
		ok    bool
		label string
	}{
		{"alpha0.27", 0, 27, true, "alpha 0.27"},
		{"alpha 0.27", 0, 27, true, "alpha 0.27"},
		{"beta1", 1001, 0, true, "Beta 1"},
		{"beta-2", 1002, 0, true, "Beta 2"},
		{"beta-3", 1003, 0, true, "Beta 3"},
		{"beta-4", 1004, 0, true, "Beta 4"},
		{"beta-5", 1005, 0, true, "Beta 5"},
		{"beta-6", 1006, 0, true, "Beta 6"},
		{"beta-7", 1007, 0, true, "Beta 7"},
		{"beta-7.1", 1007, 1, true, "Beta 7.1"},
		{"beta-8", 1008, 0, true, "Beta 8"},
		{"beta-8.1", 1008, 1, true, "Beta 8.1"},
		{"beta-9", 1009, 0, true, "Beta 9"},
		{"beta-10", 1010, 0, true, "Beta 10"},
		{"rc-1", 2001, 0, true, "RC 1"},
		{"beta1.1", 1001, 1, true, "Beta 1.1"},
		{"v1.0.0", 0, 0, false, ""},
		{"v1.0", 3001, 0, true, "1.0"},
		{"v1.1", 3001, 1, true, "1.1"},
		{"1.2", 3001, 2, true, "1.2"},
	}
	for _, c := range cases {
		maj, min, ok := parseUpdateVersion(c.in)
		if ok != c.ok || (ok && (maj != c.major || min != c.minor)) {
			t.Fatalf("parseUpdateVersion(%q) = %d,%d,%v; want %d,%d,%v", c.in, maj, min, ok, c.major, c.minor, c.ok)
		}
		if ok {
			if got := formatUpdateLabel(maj, min); got != c.label {
				t.Fatalf("label(%q) = %q, want %q", c.in, got, c.label)
			}
		}
	}
	if !versionNewer(1001, 0, 0, 27) {
		t.Fatal("beta 1 must be newer than alpha 0.27")
	}
	if versionNewer(0, 27, 1001, 0) {
		t.Fatal("alpha 0.27 must not be newer than beta 1")
	}
	curMaj, curMin := currentUpdateVersion()
	if curMaj != 3001 || curMin != 5 {
		t.Fatalf("current appVersion %q should parse as 1.5, got %d.%d", appVersion, curMaj, curMin)
	}
}
