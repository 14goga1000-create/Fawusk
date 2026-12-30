package main

import (
	"encoding/json"
	"testing"
)

func TestV2ReportJSONAndUIRenderingCompat(t *testing.T) {
	v2 := []byte(`{
  "engine": "CustomAV", "version": "Faw Edition / native integration alpha 0.13",
  "report_version": 2, "engine_version": "customav-v2/iter1", "ruleset_version": "2",
  "stats": {"duration_ms": 12, "files": 1, "decoded_stages": 1},
  "verdict": "POSITIVE HEURISTIC INDICATORS", "score": 25, "complete": true, "scan_complete": true,
  "coverage": {"status": "full", "bytes_total": 10, "bytes_scanned": 10, "files_total": 1, "files_full": 1, "files_partial": 0},
  "archive_sha256": "abc", "archive_size": 10, "container_format": "zip",
  "findings": [{"rule": "SCRIPT_OBFUSCATED_STAGE", "category": "malware", "points": 55, "path": "a.ps1", "detail": "decoded stage", "severity": "high", "confidence": "high", "stage": "decoded:1", "tags": ["obfuscation", "v2"]}],
  "files": [{"path": "a.ps1", "size": 10, "state": "blocked", "scan_complete": true, "coverage": {"status": "full", "bytes_total": 10, "bytes_scanned": 10}, "analysis": {"entropy_bits": 4.25, "packed": false, "signals": ["script"], "scripts": {"language": "powershell", "encoded_blobs": 1, "decoded_stages": 1}}}],
  "limitations": []
}`)
	var rep avResult
	if err := json.Unmarshal(v2, &rep); err != nil {
		t.Fatal(err)
	}
	ui := makeUIReport(rep)
	if ui == nil {
		t.Fatal("nil ui report")
	}
	raw, err := json.Marshal(ui)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m["report_version"] != float64(2) || m["engine_version"] != "customav-v2/iter1" || m["ruleset_version"] != "2" {
		t.Fatalf("v2 root metadata lost: %v %v %v", m["report_version"], m["engine_version"], m["ruleset_version"])
	}
	if m["stats"] == nil || m["stats"].(map[string]any)["duration_ms"] != float64(12) {
		t.Fatalf("stats lost: %v", m["stats"])
	}
	f0 := m["findings"].([]any)[0].(map[string]any)
	if f0["severity"] != "high" || f0["confidence"] != "high" || f0["stage"] != "decoded:1" || len(f0["tags"].([]any)) != 2 {
		t.Fatalf("v2 finding metadata lost: %v", f0)
	}
	a0 := m["files"].([]any)[0].(map[string]any)["analysis"].(map[string]any)
	if a0["entropy_bits"] != 4.25 || a0["scripts"].(map[string]any)["decoded_stages"] != float64(1) {
		t.Fatalf("v2 analysis lost: %v", a0)
	}
	if ui.summary() == "" || ui.state() == "" {
		t.Fatal("ui report summary/state empty")
	}

	// Encrypted FAWSEC1 envelope must preserve additive v2 fields as well.
	blob, err := sealAVReport(&rep, []byte("TestPassword-12345!"))
	if err != nil {
		t.Fatal(err)
	}
	dec, err := decryptAVReport(blob, []byte("TestPassword-12345!"))
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := json.Marshal(dec)
	var m2 map[string]any
	if err := json.Unmarshal(raw2, &m2); err != nil {
		t.Fatal(err)
	}
	if m2["report_version"] != float64(2) || m2["engine_version"] != "customav-v2/iter1" || m2["files"].([]any)[0].(map[string]any)["analysis"] == nil {
		t.Fatalf("encrypted roundtrip lost v2 fields: %v", m2)
	}

	// A v1 report (no report_version/analysis/extra finding fields) stays readable.
	v1 := []byte(`{"engine":"CustomAV","version":"v1","verdict":"NO POSITIVE MALWARE INDICATORS","score":0,"complete":true,"scan_complete":true,"coverage":{"status":"full"},"files":[],"findings":[]}`)
	var r1 avResult
	if err := json.Unmarshal(v1, &r1); err != nil {
		t.Fatal(err)
	}
	u1 := makeUIReport(r1)
	if u1 == nil || u1.state() == "" {
		t.Fatal("v1 report no longer readable")
	}
	raw1, _ := json.Marshal(u1)
	var m1 map[string]any
	_ = json.Unmarshal(raw1, &m1)
	if _, has := m1["report_version"]; has {
		// omitempty keeps v1 output clean; either way reading must succeed.
		t.Log("v1 report gained report_version field")
	}
}
