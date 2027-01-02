package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestUpdateVersionParseAndChannel(t *testing.T) {
	cases := []struct {
		in  string
		ok  bool
		maj int
		min int
	}{
		{"alpha 0.16", true, 0, 16},
		{"alpha-0.16", true, 0, 16},
		{"alpha0.15", true, 0, 15},
		{"alpha-0.16-main", true, 0, 16},
		{"Alpha0.9.2", true, 0, 9},
		{"v1.0", true, 3001, 0},
		{"v1.1", true, 3001, 1},
	}
	for _, c := range cases {
		maj, min, ok := parseUpdateVersion(c.in)
		if ok != c.ok || (ok && (maj != c.maj || min != c.min)) {
			t.Fatalf("parse %q = %d.%d,%v", c.in, maj, min, ok)
		}
	}
	if !releaseMatchesChannel("alpha-0.16-main", "main") || releaseMatchesChannel("alpha-0.16", "main") {
		t.Fatal("main channel mismatch")
	}
	if !releaseMatchesChannel("alpha-0.16", "new-engine") || releaseMatchesChannel("alpha-0.16-main", "new-engine") {
		t.Fatal("new-engine channel mismatch")
	}
	if !versionNewer(0, 16, 0, 15) || versionNewer(0, 15, 0, 16) || versionNewer(0, 15, 0, 15) {
		t.Fatal("version comparison")
	}
}

func TestUpdateCheckAgainstMockAPI(t *testing.T) {
	curMaj, curMin := currentUpdateVersion()
	next := fmt.Sprintf("alpha-0.%d", curMin+1)
	nextLabel := fmt.Sprintf("alpha 0.%d", curMin+1)
	if curMaj >= 3000 {
		next = fmt.Sprintf("%d.%d", curMaj-3000, curMin+1)
		nextLabel = next
	} else if curMaj >= 2000 {
		next = fmt.Sprintf("rc-%d.%d", curMaj-2000, curMin+1)
		nextLabel = fmt.Sprintf("RC %d.%d", curMaj-2000, curMin+1)
	} else if curMaj >= 1000 {
		next = fmt.Sprintf("beta-%d.%d", curMaj-1000, curMin+1)
		nextLabel = fmt.Sprintf("Beta %d.%d", curMaj-1000, curMin+1)
	}
	nextMain := next + "-main"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `[
			{"tag_name": %q, "name": "next main", "html_url": "https://github.com/14goga1000-create/Fawusk/releases/tag/main", "draft": false, "prerelease": true},
			{"tag_name": %q, "name": "next engine", "html_url": "https://github.com/14goga1000-create/Fawusk/releases/tag/engine", "draft": false, "prerelease": true},
			{"tag_name": "alpha0.%d", "name": "old", "html_url": "https://github.com/14goga1000-create/Fawusk/releases/tag/old", "draft": false, "prerelease": true},
			{"tag_name": %q, "name": "draft", "html_url": "https://github.com/14goga1000-create/Fawusk/releases/tag/draft", "draft": true, "prerelease": true}
		]`, nextMain, next, curMin, nextMain)
	}))
	defer srv.Close()
	oldURL, oldClient := updateAPIURL, updateHTTPClient
	updateAPIURL = srv.URL
	updateHTTPClient = &http.Client{Timeout: 5 * time.Second}
	defer func() { updateAPIURL, updateHTTPClient = oldURL, oldClient }()

	oldCh := updateChannel
	defer func() { updateChannel = oldCh }()
	updateChannel = "new-engine"
	info, ok, err := checkLatestUpdate(context.Background())
	if err != nil || !ok || info.Tag != next || info.URL != "https://github.com/14goga1000-create/Fawusk/releases/tag/engine" {
		t.Fatalf("new-engine check: %+v ok=%v err=%v", info, ok, err)
	}
	if info.Label != nextLabel {
		t.Fatalf("label %q, want %q", info.Label, nextLabel)
	}
	updateChannel = "main"
	info, ok, err = checkLatestUpdate(context.Background())
	if err != nil || !ok || info.Tag != nextMain || info.URL != "https://github.com/14goga1000-create/Fawusk/releases/tag/main" {
		t.Fatalf("main check: %+v ok=%v err=%v", info, ok, err)
	}
	_ = curMaj
}

func TestUpdateSnoozeAndNewerVersion(t *testing.T) {
	t.Setenv("FAWUSK_CONFIG_DIR", t.TempDir())
	now := time.Unix(1_800_000_000, 0)
	info := updateInfo{Tag: "alpha-0.16", Label: "alpha 0.16", Major: 0, Minor: 16}
	if err := snoozeUpdate(now, info); err != nil {
		t.Fatal(err)
	}
	st := loadUpdateState()
	if st.SnoozedVersion != "0.16" || st.SnoozedUntil != now.Add(72*time.Hour).Unix() {
		t.Fatalf("state %+v", st)
	}
	if shouldPromptUpdate(now.Add(time.Hour), info, st) {
		t.Fatal("same version should be snoozed for 3 days")
	}
	if !shouldPromptUpdate(now.Add(72*time.Hour), info, st) {
		t.Fatal("prompt expected after 3 days")
	}
	newer := updateInfo{Tag: "1.6", Label: "1.6", Major: 3001, Minor: 6}
	if !shouldPromptUpdate(now.Add(time.Hour), newer, st) {
		t.Fatal("newer release should prompt immediately")
	}
	empty := updateState{}
	if !shouldPromptUpdate(now, info, empty) {
		t.Fatal("empty state should prompt")
	}
}
