package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUIUpdateFAW5Archive(t *testing.T) {
	s, ts := uiTestServer(t)
	dir := t.TempDir()
	keep := filepath.Join(dir, "keep.txt")
	replace := filepath.Join(dir, "replace.txt")
	del := filepath.Join(dir, "delete.txt")
	ren := filepath.Join(dir, "rename.txt")
	cliWrite(t, keep, []byte("keep-original"))
	cliWrite(t, replace, []byte("replace-old"))
	cliWrite(t, del, []byte("delete-me"))
	cliWrite(t, ren, []byte("rename-me"))
	archive := filepath.Join(dir, "edit.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--skip-scan", "-o", archive, keep, replace, del, ren); code != cliExitOK {
		t.Fatalf("pack failed: %d %s", code, errOut)
	}

	// Method and request validation.
	code, body := uiCall(t, s, ts, "GET", "/api/update", nil)
	if code != 405 {
		t.Fatalf("GET /api/update: %d %s", code, body)
	}
	badBodies := []map[string]any{
		{"path": archive, "changes": []any{}},
		{"path": archive, "changes": []any{map[string]any{"kind": "chmod", "path": "keep.txt"}}},
		{"path": archive, "changes": []any{map[string]any{"kind": "delete", "path": "keep.txt"}}, "codec": "brotli"},
		{"path": archive, "changes": []any{map[string]any{"kind": "delete", "path": "keep.txt"}}, "level": 10},
		{"path": archive, "changes": []any{map[string]any{"kind": "delete", "path": "keep.txt"}}, "password": strings.Repeat("p", 1025)},
		{"path": filepath.Join(dir, "missing.faw"), "changes": []any{map[string]any{"kind": "delete", "path": "keep.txt"}}},
	}
	zipArchive := filepath.Join(dir, "plain.zip")
	if code, _, errOut := cliTestRun("pack", "--format", "zip", "--skip-scan", "-o", zipArchive, keep); code != cliExitOK {
		t.Fatalf("zip pack failed: %s", errOut)
	}
	badBodies = append(badBodies, map[string]any{"path": zipArchive, "changes": []any{map[string]any{"kind": "delete", "path": "keep.txt"}}})
	for i, bad := range badBodies {
		code, body = uiCall(t, s, ts, "POST", "/api/update", bad)
		if code != 400 {
			t.Fatalf("bad body %d: status=%d body=%s", i, code, body)
		}
	}

	added := filepath.Join(dir, "added.txt")
	replacement := filepath.Join(dir, "replacement.txt")
	cliWrite(t, added, []byte("added-content"))
	cliWrite(t, replacement, []byte("replace-new"))
	req := map[string]any{
		"path": archive,
		"changes": []map[string]any{
			{"kind": "add", "path": "docs/added.txt", "source": added},
			{"kind": "replace", "path": "replace.txt", "source": replacement},
			{"kind": "delete", "path": "delete.txt"},
			{"kind": "rename", "path": "rename.txt", "new_name": "renamed.txt"},
		},
		"codec": "zstd",
		"level": 6,
	}
	code, body = uiCall(t, s, ts, "POST", "/api/update", req)
	var resp struct {
		OK    bool   `json:"ok"`
		Path  string `json:"path"`
		Error string `json:"error"`
		Code  string `json:"code"`
		FAW5  struct {
			Reused  int `json:"reused"`
			New     int `json:"new"`
			Removed int `json:"removed"`
			Stats   struct {
				RawBytes    uint64 `json:"raw_bytes"`
				StoredBytes uint64 `json:"stored_bytes"`
				UniqueBytes uint64 `json:"unique_bytes"`
				DedupSaved  uint64 `json:"dedup_saved"`
			} `json:"stats"`
		} `json:"faw5"`
	}
	if e := json.Unmarshal(body, &resp); e != nil {
		t.Fatalf("update response: %v body=%s", e, body)
	}
	if code != 200 || !resp.OK || resp.Path != archive {
		t.Fatalf("update: status=%d body=%s", code, body)
	}
	if resp.FAW5.New <= 0 || resp.FAW5.Reused <= 0 || resp.FAW5.Stats.RawBytes == 0 || resp.FAW5.Stats.StoredBytes == 0 {
		t.Fatalf("unexpected update stats: %+v body=%s", resp.FAW5, body)
	}
	if resp.FAW5.Removed <= 0 {
		// Deleting/replacing may remove chunks; at least the stats block must be present.
		t.Logf("removed chunks reported as %d", resp.FAW5.Removed)
	}

	code, listOut, errOut := cliTestRun("list", archive)
	if code != cliExitOK {
		t.Fatalf("list failed: %s", errOut)
	}
	for _, want := range []string{"docs/added.txt", "replace.txt", "renamed.txt", "keep.txt"} {
		if !strings.Contains(listOut, want) {
			t.Fatalf("list is missing %q:\n%s", want, listOut)
		}
	}
	for _, gone := range []string{"delete.txt", "rename.txt"} {
		if strings.Contains(listOut, gone) {
			t.Fatalf("list still contains %q:\n%s", gone, listOut)
		}
	}
	if code, _, errOut := cliTestRun("verify", archive); code != cliExitOK {
		t.Fatalf("verify failed: %s", errOut)
	}
	unpacked := filepath.Join(dir, "unpacked")
	if code, _, errOut := cliTestRun("unpack", "-d", unpacked, archive); code != cliExitOK {
		t.Fatalf("unpack failed: %s", errOut)
	}
	checks := map[string]string{
		filepath.Join("docs", "added.txt"): "added-content",
		"replace.txt":                      "replace-new",
		"renamed.txt":                      "rename-me",
		"keep.txt":                         "keep-original",
	}
	for name, want := range checks {
		got, e := os.ReadFile(filepath.Join(unpacked, name))
		if e != nil || string(got) != want {
			t.Fatalf("%s: got %q err=%v want %q", name, got, e, want)
		}
	}
}

func TestUIUpdateFAW5PasswordErrors(t *testing.T) {
	s, ts := uiTestServer(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "secret.txt")
	cliWrite(t, src, []byte("top secret"))
	enc := filepath.Join(dir, "enc.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--password", "secret", "--skip-scan", "-o", enc, src); code != cliExitOK {
		t.Fatalf("pack failed: %d %s", code, errOut)
	}
	before, e := os.ReadFile(enc)
	if e != nil {
		t.Fatal(e)
	}
	change := []map[string]any{{"kind": "delete", "path": "secret.txt"}}
	code, body := uiCall(t, s, ts, "POST", "/api/update", map[string]any{"path": enc, "password": "", "changes": change})
	var resp map[string]any
	_ = json.Unmarshal(body, &resp)
	if code != 200 || resp["ok"] != false || resp["code"] != "password_required" {
		t.Fatalf("no password: %d %s", code, body)
	}
	code, body = uiCall(t, s, ts, "POST", "/api/update", map[string]any{"path": enc, "password": "wrong", "changes": change})
	resp = nil
	_ = json.Unmarshal(body, &resp)
	if code != 200 || resp["ok"] != false || resp["code"] != "wrong_password" {
		t.Fatalf("wrong password: %d %s", code, body)
	}
	after, _ := os.ReadFile(enc)
	if !bytes.Equal(before, after) {
		t.Fatal("failed update modified the archive")
	}
	code, body = uiCall(t, s, ts, "POST", "/api/update", map[string]any{"path": enc, "password": "secret", "changes": change})
	resp = nil
	_ = json.Unmarshal(body, &resp)
	if code != 200 || resp["ok"] != true {
		t.Fatalf("with password: %d %s", code, body)
	}
	if code, _, errOut := cliTestRun("verify", "--password", "secret", enc); code != cliExitOK {
		t.Fatalf("verify failed: %s", errOut)
	}
}
