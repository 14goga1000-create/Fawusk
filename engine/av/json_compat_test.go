package av

import (
	"context"
	"encoding/json"
	"testing"
)

func TestIterAReportJSONCompatibility(t *testing.T) {
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	r, err := Scan(context.Background(), Input{Name: "e.txt", Data: eicar}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"engine", "version", "report_version", "engine_version", "ruleset_version", "verdict", "state", "archive_sha256", "archive_size", "container_format", "scan_scope", "outer_integrity_ok", "user_override", "report_truncated", "checked_at", "complete", "scan_complete", "score", "malware_signal_score", "test_signal_score", "review_signal_score", "findings", "files", "coverage", "limitations", "stats"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("missing report key %q in %s", k, b)
		}
	}
	if m["report_version"].(float64) != 2 || m["engine_version"] != "lawo-av/1.2.0" || m["version"] != "1.2.0" {
		t.Fatalf("bad version fields: %s", b)
	}
	f0 := m["findings"].([]any)[0].(map[string]any)
	for _, k := range []string{"severity", "rule", "path", "detail", "category", "points"} {
		if _, ok := f0[k]; !ok {
			t.Fatalf("missing finding key %q", k)
		}
	}
	file0 := m["files"].([]any)[0].(map[string]any)
	for _, k := range []string{"path", "size", "sha256", "format", "state", "entry", "container_format", "scan_complete", "verdict", "complete", "coverage", "analysis"} {
		if _, ok := file0[k]; !ok {
			t.Fatalf("missing file key %q", k)
		}
	}
	cov := m["coverage"].(map[string]any)
	for _, k := range []string{"status", "bytes_total", "bytes_analyzed", "files_total", "files_full", "files_partial", "files_none"} {
		if _, ok := cov[k]; !ok {
			t.Fatalf("missing coverage key %q", k)
		}
	}
	var mirror struct {
		Engine         string         `json:"engine"`
		ReportVersion  int            `json:"report_version"`
		EngineVersion  string         `json:"engine_version"`
		RulesetVersion string         `json:"ruleset_version"`
		Verdict        string         `json:"verdict"`
		Score          int            `json:"score"`
		Complete       bool           `json:"complete"`
		ScanComplete   bool           `json:"scan_complete"`
		Findings       []Finding      `json:"findings"`
		Files          []File         `json:"files"`
		Coverage       Coverage       `json:"coverage"`
		Stats          *avResultStats `json:"stats"`
	}
	if err := json.Unmarshal(b, &mirror); err != nil || mirror.ReportVersion != 2 || mirror.Engine != "LawoAV" || mirror.Score != 100 || !mirror.Complete || len(mirror.Findings) != 1 || len(mirror.Files) != 1 || mirror.Stats == nil {
		t.Fatalf("Fawusk-style mirror decode failed: err=%v mirror=%+v", err, mirror)
	}
}
