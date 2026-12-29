package av

import (
	"encoding/json"
	"strings"
	"testing"
)

func v7CheckFinding(t *testing.T, f Finding, rule string) {
	t.Helper()
	if f.Rule != rule || f.RuleID != rule {
		t.Fatalf("rule/rule_id mismatch: rule=%q rule_id=%q", f.Rule, f.RuleID)
	}
	if len(f.Evidence) == 0 || len(f.Evidence) > v7MaxEvidence {
		t.Fatalf("unexpected evidence count: %d", len(f.Evidence))
	}
	for _, e := range f.Evidence {
		if e == "" || len(e) > v7MaxEvidenceLen {
			t.Fatalf("bad evidence item length: %d", len(e))
		}
	}
	if f.Snippet == "" || len(f.Snippet) > v7MaxSnippetLen {
		t.Fatalf("bad snippet length: %d (%q)", len(f.Snippet), f.Snippet)
	}
	for i := 0; i < len(f.Snippet); i++ {
		if f.Snippet[i] < 0x20 || f.Snippet[i] == 0x7f {
			t.Fatalf("control byte in snippet: %q", f.Snippet)
		}
	}
}

func TestV7EvidenceSnippetEICAR(t *testing.T) {
	eicar := []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*")
	r, err := Scan(nil, Input{Name: "eicar.com", Data: eicar}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) == 0 {
		t.Fatal("EICAR not detected")
	}
	f := r.Findings[0]
	v7CheckFinding(t, f, "KNOWN_TEST_SIGNATURE")
	if !strings.Contains(f.Snippet, "X5O!P%@AP") {
		t.Fatalf("snippet does not show EICAR prefix: %q", f.Snippet)
	}
	b, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"rule_id"`, `"evidence"`, `"snippet"`} {
		if !strings.Contains(string(b), key) {
			t.Fatalf("JSON missing %s: %s", key, b)
		}
	}
}

func TestV7EvidenceSnippetScriptFinding(t *testing.T) {
	ps := []byte("Write-Host hi\npowershell -enc SQBFAFgA\n")
	ps = append(ps, strings.Repeat("x", 400)...)
	r, err := Scan(nil, Input{Name: "stage.ps1", Data: ps}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, f := range r.Findings {
		if f.Rule == "SCRIPT_CAPABILITY" {
			v7CheckFinding(t, f, "SCRIPT_CAPABILITY")
			found = true
		}
	}
	if !found {
		t.Fatalf("SCRIPT_CAPABILITY not found: %+v", r.Findings)
	}
}

func TestV7BoundedBinarySnippetAndCleanCorpus(t *testing.T) {
	bin := make([]byte, 2048)
	copy(bin, []byte("MZ"+strings.Repeat("\x00\xff\x01", 300)))
	bin = append(bin, []byte("IsDebuggerPresent CheckRemoteDebuggerPresent NtQueryInformationProcess")...)
	r, err := Scan(nil, Input{Name: "ad.bin", Data: bin}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Findings {
		if f.RuleID != f.Rule || len(f.Evidence) == 0 || len(f.Evidence) > v7MaxEvidence || len(f.Snippet) > v7MaxSnippetLen {
			t.Fatalf("bad bounded evidence/snippet: %+v", f)
		}
		for i := 0; i < len(f.Snippet); i++ {
			if f.Snippet[i] < 0x20 || f.Snippet[i] == 0x7f {
				t.Fatalf("control byte in binary snippet: %q", f.Snippet)
			}
		}
	}
	clean := []struct{ name, body string }{
		{"main.go", "package main\nfunc main() { println(\"hi\") }\n"},
		{"notes.md", "# notes\nexample configuration documentation\n"},
		{"config.json", `{"name":"fawusk","debug":false,"items":[1,2,3]}` + "\n"},
		{"readme.txt", "The quick brown fox jumps over the lazy dog.\n"},
		{"util.sh", "#!/bin/sh\necho hello\nls -la\n"},
		{"index.html", "<!doctype html><html><body><h1>Hello</h1></body></html>\n"},
	}
	for _, tc := range clean {
		rc, err := Scan(nil, Input{Name: tc.name, Data: []byte(tc.body)}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if len(rc.Findings) != 0 {
			t.Fatalf("clean %s flagged: %+v", tc.name, rc.Findings)
		}
	}
}
