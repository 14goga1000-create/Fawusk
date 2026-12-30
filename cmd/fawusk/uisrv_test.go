package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func uiTestServer(t *testing.T) (*uiServer, *httptest.Server) {
	t.Helper()
	old := currentSettings()
	cfg := filepath.Join(t.TempDir(), "cfg")
	t.Setenv("FAWUSK_CONFIG_DIR", cfg)
	applySettings(defaultSettings())
	t.Cleanup(func() { settingsValue.Store(&old) })
	s := newUIServer()
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	return s, ts
}

func uiCall(t *testing.T, s *uiServer, ts *httptest.Server, method, path string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		rd = bytes.NewReader(b)
	}
	req, e := http.NewRequest(method, ts.URL+path, rd)
	if e != nil {
		t.Fatal(e)
	}
	if s != nil {
		req.Header.Set("X-Fawusk-Token", s.token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func TestUIServerAuthAndStatic(t *testing.T) {
	s, ts := uiTestServer(t)
	code, _ := uiCall(t, nil, ts, "GET", "/api/state", nil)
	if code != 403 {
		t.Fatalf("missing token must be forbidden, got %d", code)
	}
	bad := newUIServer()
	code, _ = uiCall(t, bad, ts, "POST", "/api/quit", map[string]any{})
	if code != 403 {
		t.Fatalf("wrong token must be forbidden, got %d", code)
	}
	for _, p := range []string{"/", "/app.js", "/style.css"} {
		code, b := uiCall(t, nil, ts, "GET", p, nil)
		if code != 200 || len(b) < 100 {
			t.Fatalf("asset %s: code=%d len=%d", p, code, len(b))
		}
	}
	code, b := uiCall(t, s, ts, "GET", "/api/state", nil)
	if code != 200 || !strings.Contains(string(b), appVersion) {
		t.Fatalf("state: %d %s", code, b)
	}
}

func TestUIServerDirPackUnpackPreview(t *testing.T) {
	s, ts := uiTestServer(t)
	root := t.TempDir()
	src := filepath.Join(root, "Демо")
	os.MkdirAll(filepath.Join(src, "docs"), 0700)
	os.WriteFile(filepath.Join(src, "notes.txt"), []byte("ordinary notes\n"), 0600)
	os.WriteFile(filepath.Join(src, "docs", "readme.txt"), []byte("nested readme\n"), 0600)
	home := filepath.Join(root, "home")
	os.Mkdir(home, 0700)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// directory listing
	code, b := uiCall(t, s, ts, "GET", "/api/fs?path="+url.QueryEscape(root), nil)
	if code != 200 || !strings.Contains(string(b), `"ok":true`) || !strings.Contains(string(b), "Демо") {
		t.Fatalf("fs: %d %s", code, b)
	}
	// open folder
	code, b = uiCall(t, s, ts, "POST", "/api/open", map[string]any{"path": src})
	if code != 200 || !strings.Contains(string(b), `"kind":"dir"`) || !strings.Contains(string(b), "notes.txt") {
		t.Fatalf("open dir: %d %s", code, b)
	}
	// open plain file
	code, b = uiCall(t, s, ts, "POST", "/api/open", map[string]any{"path": filepath.Join(src, "notes.txt")})
	if code != 200 || !strings.Contains(string(b), `"kind":"file"`) {
		t.Fatalf("open file: %d %s", code, b)
	}

	// pack without scan (explicit option) into a ZIP
	outZip := filepath.Join(root, "demo.zip")
	code, b = uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": []string{src}, "format": "zip", "level": 1, "output": outZip, "skip_scan": true})
	if code != 200 || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("pack zip: %d %s", code, b)
	}
	if _, e := os.Stat(outZip); e != nil {
		t.Fatal("zip not created", e)
	}
	// pack FAW3 with CustomAV scan
	outFaw := filepath.Join(root, "demo.faw")
	code, b = uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": []string{src}, "format": "faw3", "level": 1, "output": outFaw})
	if code != 200 || !strings.Contains(string(b), `"ok":true`) || !strings.Contains(string(b), `"state":"clear"`) {
		t.Fatalf("pack faw3: %d %s", code, b)
	}
	// wrong extension / existing destination rejected
	code, _ = uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": []string{src}, "format": "faw3", "level": 1, "output": filepath.Join(root, "wrong.zip")})
	if code != 400 {
		t.Fatalf("wrong ext must be 400, got %d", code)
	}
	code, _ = uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": []string{src}, "format": "faw3", "level": 1, "output": outFaw})
	if code != 400 {
		t.Fatalf("existing output must be 400, got %d", code)
	}

	// open archive: entries + CustomAV clear
	code, b = uiCall(t, s, ts, "POST", "/api/open", map[string]any{"path": outFaw})
	var opened struct {
		Kind    string    `json:"kind"`
		Entries []uiEntry `json:"entries"`
		AV      *struct {
			State     string `json:"state"`
			Permitted bool   `json:"permitted"`
		} `json:"av"`
	}
	if e := json.Unmarshal(b, &opened); e != nil || code != 200 || opened.Kind != "archive" || opened.AV == nil || opened.AV.State != "clear" || !opened.AV.Permitted {
		t.Fatalf("open archive: err=%v code=%d", e, code)
	}
	if len(opened.Entries) == 0 {
		t.Fatal("no entries")
	}

	// unpack all into a new folder
	dest := filepath.Join(root, "out-all")
	code, b = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": outFaw, "dest": dest})
	if code != 200 || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("unpack: %d %s", code, b)
	}
	if got, e := os.ReadFile(filepath.Join(dest, "Демо", "notes.txt")); e != nil || string(got) != "ordinary notes\n" {
		t.Fatalf("unpacked content: %q %v", got, e)
	}
	// existing destination rejected
	code, _ = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": outFaw, "dest": dest})
	if code != 400 {
		t.Fatalf("existing dest must be 400, got %d", code)
	}
	// selective unpack of one file
	destSel := filepath.Join(root, "out-sel")
	code, b = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": outFaw, "dest": destSel, "selected": []map[string]any{{"name": "Демо/docs/readme.txt", "directory": false}}})
	if code != 200 || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("selective unpack: %d %s", code, b)
	}
	if got, e := os.ReadFile(filepath.Join(destSel, "Демо", "docs", "readme.txt")); e != nil || string(got) != "nested readme\n" {
		t.Fatalf("selected content: %q %v", got, e)
	}
	if _, e := os.Stat(filepath.Join(destSel, "Демо", "notes.txt")); !os.IsNotExist(e) {
		t.Fatal("unselected file was written")
	}

	// preview of a permitted text entry
	code, b = uiCall(t, s, ts, "POST", "/api/preview", map[string]any{"path": outFaw, "name": "Демо/notes.txt"})
	if code != 200 || string(b) != "ordinary notes\n" {
		t.Fatalf("preview: %d %q", code, b)
	}
	// preview of a disallowed type (.txt renamed? scripts are not in the preview list)
	os.WriteFile(filepath.Join(src, "run.sh"), []byte("echo hi\n"), 0600)
	outSh := filepath.Join(root, "sh.zip")
	uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": []string{src}, "format": "zip", "level": 1, "output": outSh, "skip_scan": true})
	code, _ = uiCall(t, s, ts, "POST", "/api/preview", map[string]any{"path": outSh, "name": "Демо/run.sh"})
	if code != 403 {
		t.Fatalf("script preview must be 403, got %d", code)
	}
}

func TestUIServerThreatBlocked(t *testing.T) {
	s, ts := uiTestServer(t)
	root := t.TempDir()
	src := filepath.Join(root, "bad")
	os.Mkdir(src, 0700)
	os.WriteFile(filepath.Join(src, "eicar.com"), avEICAR(t), 0600)
	out := filepath.Join(root, "bad.faw")
	// scanned packing must block publication
	code, b := uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": []string{src}, "format": "faw3", "level": 1, "output": out})
	if code != 200 || !strings.Contains(string(b), `"ok":false`) || !strings.Contains(string(b), `"state":"test"`) {
		t.Fatalf("blocked pack response: %d %s", code, b)
	}
	if _, e := os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("blocked archive was published")
	}
	// explicit skip scan creates it; opening/unpacking/preview stay blocked
	code, b = uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": []string{src}, "format": "faw3", "level": 1, "output": out, "skip_scan": true})
	if code != 200 || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("skip pack: %d %s", code, b)
	}
	code, b = uiCall(t, s, ts, "POST", "/api/open", map[string]any{"path": out})
	if code != 200 || !strings.Contains(string(b), `"state":"test"`) || !strings.Contains(string(b), `"permitted":false`) {
		t.Fatalf("open threat archive: %d %s", code, b)
	}
	dest := filepath.Join(root, "out")
	code, b = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": out, "dest": dest})
	if code != 200 || !strings.Contains(string(b), `"ok":false`) {
		t.Fatalf("unpack threat: %d %s", code, b)
	}
	if _, e := os.Stat(dest); !os.IsNotExist(e) {
		t.Fatal("threat archive was unpacked")
	}
	code, _ = uiCall(t, s, ts, "POST", "/api/preview", map[string]any{"path": out, "name": "bad/eicar.com"})
	if code != 403 {
		t.Fatalf("preview threat must be 403, got %d", code)
	}
}

func TestUIServerSettings(t *testing.T) {
	s, ts := uiTestServer(t)
	code, b := uiCall(t, s, ts, "POST", "/api/settings", map[string]any{"language": "EN", "cpu": 2, "memory_mib": 1024})
	if code != 200 || !strings.Contains(string(b), `"language":"EN"`) {
		t.Fatalf("settings: %d %s", code, b)
	}
	if currentSettings().Language != "EN" || currentSettings().CPU != 2 {
		t.Fatalf("settings not applied: %+v", currentSettings())
	}
	code, _ = uiCall(t, s, ts, "POST", "/api/settings", map[string]any{"language": "EN", "cpu": 3, "memory_mib": 1024})
	if code != 400 {
		t.Fatalf("invalid cpu must be 400, got %d", code)
	}
	// quit endpoint invokes the callback
	called := make(chan bool, 1)
	s.onQuit = func() { called <- true }
	code, _ = uiCall(t, s, ts, "POST", "/api/quit", map[string]any{})
	if code != 200 {
		t.Fatalf("quit: %d", code)
	}
	select {
	case <-called:
	case <-time.After(3 * time.Second):
		t.Fatal("quit callback was not called")
	}
	// the local UI list API must not leak anything outside the requested path: plain listing of root works
	code, _ = uiCall(t, s, ts, "GET", "/api/fs?path="+url.QueryEscape(t.TempDir()), nil)
	if code != 200 {
		t.Fatalf("fs temp: %d", code)
	}
	// linuxui asset sanity: app.js contains the API endpoints used by the server
	js, _ := uiFiles.ReadFile("linuxui/app.js")
	for _, needle := range []string{"/api/state", "/api/open", "/api/pack", "/api/unpack", "/api/preview", "/api/fs", "/api/settings", "/api/quit"} {
		if !strings.Contains(string(js), needle) {
			t.Fatalf("app.js does not reference %s", needle)
		}
	}
}
