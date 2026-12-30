package main

import (
	"strings"
	"testing"
)

func TestUIBeta2HistoryPrivacyAndBounds(t *testing.T) {
	b, err := uiFiles.ReadFile("linuxui/app.js")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	wants := []string{
		"var ACTIVITY_MAX = 20",
		"sessionStorage.setItem(ACTIVITY_KEY",
		"rows.map(sanitizeActivityRow)",
		"Object.prototype.hasOwnProperty.call(kinds, x.kind)",
		"Object.prototype.hasOwnProperty.call(statuses, x.status)",
		"input: safeActivityName(x.input)",
		"output: safeActivityName(x.output)",
		"name: safeActivityName(x.name)",
		"if (!run || run.recorded || !run.kind) return",
	}
	for _, want := range wants {
		if !strings.Contains(s, want) {
			t.Errorf("app.js is missing history invariant %q", want)
		}
	}
	start := strings.Index(s, "function sanitizeActivityRow(x)")
	end := strings.Index(s, "function activityKindLabel(kind)")
	if start < 0 || end <= start {
		t.Fatal("cannot isolate activity persistence code")
	}
	persistence := strings.ToLower(s[start:end])
	for _, forbidden := range []string{"password", "token", "localstorage"} {
		if strings.Contains(persistence, forbidden) {
			t.Errorf("activity persistence references forbidden data %q", forbidden)
		}
	}

	index, err := uiFiles.ReadFile("linuxui/index.html")
	if err != nil {
		t.Fatal(err)
	}
	activityList := string(index)
	start = strings.Index(activityList, `<ol id="activityList"`)
	if start < 0 {
		t.Fatal("index.html is missing the activity history list")
	}
	end = strings.Index(activityList[start:], ">")
	if end < 0 {
		t.Fatal("index.html has an incomplete activity history list tag")
	}
	if tag := activityList[start : start+end+1]; strings.Contains(tag, "aria-live") {
		t.Errorf("activity history must not reannounce the whole list: %s", tag)
	}
}
