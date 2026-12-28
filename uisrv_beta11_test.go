package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func uiAuthedRaw(t *testing.T, s *uiServer, tsURL, method, path, body string) (*http.Response, []byte) {
	t.Helper()
	req, e := http.NewRequest(method, strings.TrimRight(tsURL, "/")+path, strings.NewReader(body))
	if e != nil {
		t.Fatal(e)
	}
	req.Header.Set("X-Fawusk-Token", s.token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, e := http.DefaultClient.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func TestUIBeta11JSONBody(t *testing.T) {
	s, ts := uiTestServer(t)
	valid := `{"language":"RU","cpu":0,"memory_mib":1024}`
	resp, b := uiAuthedRaw(t, s, ts.URL, "POST", "/api/settings", valid+"\n  ")
	if resp.StatusCode != 200 {
		t.Fatalf("valid body with trailing whitespace: %d %s", resp.StatusCode, b)
	}
	for _, bad := range []string{
		`{"language":"RU","cpu":0,"memory_mib":1024}{"x":1}`,
		`{"language":"RU","cpu":0,"memory_mib":1024} garbage`,
		`{"language":"RU","cpu":0,"memory_mib":1024}[]`,
		`null`,
	} {
		resp, b = uiAuthedRaw(t, s, ts.URL, "POST", "/api/settings", bad)
		if resp.StatusCode != 400 {
			t.Fatalf("malformed body %q must be 400, got %d %s", bad, resp.StatusCode, b)
		}
	}
}

func TestUIBeta11Methods(t *testing.T) {
	s, ts := uiTestServer(t)
	quitCalled := make(chan struct{}, 1)
	s.onQuit = func() {
		select {
		case quitCalled <- struct{}{}:
		default:
		}
	}
	cases := []struct {
		method string
		path   string
		allow  string
	}{
		{"POST", "/api/state", "GET"},
		{"PUT", "/api/fs?path=" + url.QueryEscape(t.TempDir()), "GET"},
		{"POST", "/api/progress", "GET"},
		{"DELETE", "/api/update-check", "GET, POST"},
		{"GET", "/api/update-snooze", "POST"},
		{"GET", "/api/quit", "POST"},
		{"GET", "/api/settings", "POST"},
		{"GET", "/api/open", "POST"},
		{"GET", "/api/pack", "POST"},
		{"GET", "/api/unpack", "POST"},
		{"GET", "/api/preview", "POST"},
	}
	for _, c := range cases {
		req, e := http.NewRequest(c.method, ts.URL+c.path, nil)
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("X-Fawusk-Token", s.token)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 405 {
			t.Fatalf("%s %s: want 405, got %d", c.method, c.path, resp.StatusCode)
		}
		if got := resp.Header.Get("Allow"); got != c.allow {
			t.Fatalf("%s %s: Allow=%q want %q", c.method, c.path, got, c.allow)
		}
	}
	select {
	case <-quitCalled:
		t.Fatal("GET /api/quit invoked quit callback")
	case <-time.After(40 * time.Millisecond):
	}
	resp, b := uiAuthedRaw(t, s, ts.URL, "POST", "/api/quit", "")
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("POST quit: %d %s", resp.StatusCode, b)
	}
	select {
	case <-quitCalled:
	case <-time.After(2 * time.Second):
		t.Fatal("POST /api/quit did not invoke quit callback")
	}
}

func TestUIBeta11UpdateSnoozeValidation(t *testing.T) {
	s, ts := uiTestServer(t)
	for _, bad := range []string{`{`, `null`, `{}`, `{"version":""}`, `{"version":"   "}`, `{"version":"Beta 1.1"} trailing`} {
		resp, b := uiAuthedRaw(t, s, ts.URL, "POST", "/api/update-snooze", bad)
		if resp.StatusCode != 400 {
			t.Fatalf("bad snooze body %q: want 400, got %d %s", bad, resp.StatusCode, b)
		}
	}
	resp, b := uiAuthedRaw(t, s, ts.URL, "POST", "/api/update-snooze", `{"version":"Beta 1.1"}`)
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("valid snooze: %d %s", resp.StatusCode, b)
	}
	// Restore a clean snooze state for other tests via the same API.
	_, _ = uiAuthedRaw(t, s, ts.URL, "POST", "/api/update-snooze", `{"version":"Beta 99.99"}`)
}

func TestUIBeta11PasswordLengthLimits(t *testing.T) {
	s, ts := uiTestServer(t)
	root := t.TempDir()
	plain := filepath.Join(root, "notes.txt")
	if e := os.WriteFile(plain, []byte("hello\n"), 0600); e != nil {
		t.Fatal(e)
	}
	long := strings.Repeat("a", 1025)
	exact := strings.Repeat("a", 1024)
	reqs := []map[string]any{
		{"path": plain, "password": long},
	}
	for _, body := range reqs {
		code, b := uiCall(t, s, ts, "POST", "/api/open", body)
		if code != 400 || !strings.Contains(string(b), "password") {
			t.Fatalf("open long password: %d %s", code, b)
		}
	}
	code, b := uiCall(t, s, ts, "POST", "/api/open", map[string]any{"path": plain, "password": exact})
	if code != 200 || !strings.Contains(string(b), `"kind":"file"`) {
		t.Fatalf("open 1024-byte password must pass validation: %d %s", code, b)
	}
	code, b = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": plain, "dest": filepath.Join(root, "out"), "password": long})
	if code != 400 || !strings.Contains(string(b), "password") {
		t.Fatalf("unpack long password: %d %s", code, b)
	}
	code, b = uiCall(t, s, ts, "POST", "/api/preview", map[string]any{"path": plain, "name": "notes.txt", "password": long})
	if code != 400 || !strings.Contains(string(b), "password") {
		t.Fatalf("preview long password: %d %s", code, b)
	}
}

func TestUIBeta11PackRejectsBlankInputPaths(t *testing.T) {
	s, ts := uiTestServer(t)
	root := t.TempDir()
	out := filepath.Join(root, "out.zip")
	for _, paths := range [][]string{{""}, {"   "}, {root, " "}} {
		code, b := uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": paths, "format": "zip", "level": 1, "output": out, "skip_scan": true})
		if code != 400 {
			t.Fatalf("blank input path %q must be 400, got %d %s", paths, code, b)
		}
		if _, e := os.Stat(out); !os.IsNotExist(e) {
			t.Fatal("archive was created for blank input path")
		}
	}
}

func TestUIBeta11UnpackAndPreviewRequireRegularFile(t *testing.T) {
	s, ts := uiTestServer(t)
	dir := t.TempDir()
	code, _ := uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": dir, "dest": filepath.Join(dir, "out")})
	if code != 400 {
		t.Fatalf("unpack directory: want 400, got %d", code)
	}
	code, _ = uiCall(t, s, ts, "POST", "/api/preview", map[string]any{"path": dir, "name": "notes.txt"})
	if code != 400 {
		t.Fatalf("preview directory as archive: want 400, got %d", code)
	}
	missing := filepath.Join(dir, "missing.faw")
	code, _ = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": missing, "dest": filepath.Join(dir, "out2")})
	if code != 400 {
		t.Fatalf("unpack missing archive: want 400, got %d", code)
	}
	code, _ = uiCall(t, s, ts, "POST", "/api/preview", map[string]any{"path": missing, "name": "notes.txt"})
	if code != 400 {
		t.Fatalf("preview missing archive: want 400, got %d", code)
	}
}

func TestUIBeta11FSListingFollowsSymlinkDir(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real-dir")
	if e := os.Mkdir(real, 0700); e != nil {
		t.Fatal(e)
	}
	target := filepath.Join(root, "data.txt")
	if e := os.WriteFile(target, []byte("12345"), 0600); e != nil {
		t.Fatal(e)
	}
	linkDir := filepath.Join(root, "link-dir")
	if e := os.Symlink(real, linkDir); e != nil {
		t.Skipf("symlink unavailable: %v", e)
	}
	linkFile := filepath.Join(root, "link-file.txt")
	if e := os.Symlink(target, linkFile); e != nil {
		t.Skipf("file symlink unavailable: %v", e)
	}
	l, e := uiFSListing(root)
	if e != nil {
		t.Fatal(e)
	}
	got := map[string]uiEntry{}
	for _, en := range l.Entries {
		got[en.Name] = en
	}
	d := got["link-dir"]
	if !d.Dir || d.Kind != "folder" {
		t.Fatalf("symlink dir listed as %+v", d)
	}
	f := got["link-file.txt"]
	if f.Dir {
		t.Fatalf("symlink file listed as dir: %+v", f)
	}
	if !f.SizeKnown || f.Size != 5 {
		t.Fatalf("symlink file size not resolved: %+v", f)
	}
}

func TestUIBeta11ConcurrentProgressActive(t *testing.T) {
	resetWebWorkForTest()
	a := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, "web-beta11-a"))
	b := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, "web-beta11-b"))
	emitWorkProgress(a, "pack", 1, 2)
	emitWorkProgress(b, "read", 3, 4)
	endWebWorkProgressID("web-beta11-b")
	if snap := webWorkProgressSnapshotID("web-beta11-a"); snap["active"] != true || snap["phase"] != "pack" {
		t.Fatalf("first progress changed when second ended: %#v", snap)
	}
	endWebWorkProgressID("web-beta11-a")
}

func TestUIBeta2ProgressOperationIDValidation(t *testing.T) {
	s, ts := uiTestServer(t)
	resp, body := uiAuthedRaw(t, s, ts.URL, "GET", "/api/progress?id=bad%2Fpath", "")
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), `"ok":false`) {
		t.Fatalf("invalid progress operation ID: %d %s", resp.StatusCode, body)
	}
}

func TestUIBeta2ProgressOperationHeaderIsolation(t *testing.T) {
	resetWebWorkForTest()
	s, ts := uiTestServer(t)

	ctxA := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, "web-request-alpha"))
	ctxB := withWebWorkProgress(context.WithValue(context.Background(), webWorkIDKey{}, "web-request-bravo"))
	emitWorkProgress(ctxA, "pack", 100, 400)
	emitWorkProgress(ctxB, "read", 300, 600)

	for _, tc := range []struct {
		id    string
		phase string
		done  float64
	}{
		{"web-request-alpha", "pack", 100},
		{"web-request-bravo", "read", 300},
	} {
		resp, body := uiAuthedRaw(t, s, ts.URL, "GET", "/api/progress?id="+tc.id, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("progress %s status=%d body=%s", tc.id, resp.StatusCode, body)
		}
		var got map[string]any
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if got["operation_id"] != tc.id || got["phase"] != tc.phase || got["done"] != tc.done {
			t.Fatalf("progress %s crossed request state: %#v", tc.id, got)
		}
	}
	endWebWorkProgressID("web-request-alpha")
	endWebWorkProgressID("web-request-bravo")
}

func TestUIBeta11PreviewDispositionAndUnicode(t *testing.T) {
	s, ts := uiTestServer(t)
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if e := os.MkdirAll(src, 0700); e != nil {
		t.Fatal(e)
	}
	files := map[string]string{
		"clip.mkv":    "not really a video",
		"заметка.txt": "привет\n",
		"notes.txt":   "hello\n",
	}
	for name, body := range files {
		if e := os.WriteFile(filepath.Join(src, name), []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	docx, e := os.Create(filepath.Join(src, "report.docx"))
	if e != nil {
		t.Fatal(e)
	}
	zw := zip.NewWriter(docx)
	w, e := zw.Create("[Content_Types].xml")
	if e == nil {
		_, e = w.Write([]byte(`<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`))
	}
	if e == nil {
		w, e = zw.Create("word/document.xml")
		if e == nil {
			_, e = w.Write([]byte(`<?xml version="1.0"?><w:document xmlns:w="x"><w:body><w:p/></w:body></w:document>`))
		}
	}
	if e == nil {
		e = zw.Close()
	}
	if ce := docx.Close(); e == nil {
		e = ce
	}
	if e != nil {
		t.Fatal(e)
	}
	zipPath := filepath.Join(root, "preview.zip")
	code, b := uiCall(t, s, ts, "POST", "/api/pack", map[string]any{"paths": []string{src}, "format": "zip", "level": 1, "output": zipPath, "skip_scan": true})
	if code != 200 || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("pack zip: %d %s", code, b)
	}
	check := func(entry, wantDisp string) {
		body := `{"path":` + mustJSON(zipPath) + `,"name":` + mustJSON("src/"+entry) + `}`
		resp, raw := uiAuthedRaw(t, s, ts.URL, "POST", "/api/preview", body)
		if resp.StatusCode != 200 {
			t.Fatalf("preview %s: %d %s", entry, resp.StatusCode, raw)
		}
		cd := resp.Header.Get("Content-Disposition")
		mt, params, e := mime.ParseMediaType(cd)
		if e != nil || mt != wantDisp || params["filename"] != entry {
			t.Fatalf("preview %s disposition %q parsed mt=%q filename=%q err=%v", entry, cd, mt, params["filename"], e)
		}
	}
	check("clip.mkv", "inline")
	check("report.docx", "attachment")
	check("заметка.txt", "inline")
	check("notes.txt", "inline")
}

func mustJSON(v string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSpace(buf.String())
}
