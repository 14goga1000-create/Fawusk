package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestV14UpdateURLPolicy(t *testing.T) {
	for _, good := range []string{
		"https://github.com/14goga1000-create/Fawusk/releases/download/1.4/Fawusk-1.4-setup.exe",
		"https://objects.githubusercontent.com/github-production-release-asset/1",
		"https://release-assets.githubusercontent.com/github-production-release-asset/1",
	} {
		if err := validateUpdateURL(good); err != nil {
			t.Fatalf("expected allowed URL %q: %v", good, err)
		}
	}
	for _, bad := range []string{
		"",
		"http://github.com/14goga1000-create/Fawusk/releases/download/1.4/x.exe",
		"https://evil.example/Fawusk-1.4-setup.exe",
		"https://github.com@evil.example/x.exe",
		"https://github.com.evil.example/x.exe",
		"file:///etc/passwd",
		"https://github.com:badport/x",
	} {
		if err := validateUpdateURL(bad); err == nil {
			t.Fatalf("expected reject for %q", bad)
		}
	}
	if err := validateUpdateWebURL("https://github.com/14goga1000-create/Fawusk/releases/tag/1.4"); err != nil {
		t.Fatalf("release page should be allowed: %v", err)
	}
	for _, bad := range []string{
		"https://objects.githubusercontent.com/x",
		"http://github.com/14goga1000-create/Fawusk/releases/tag/1.4",
		"javascript:alert(1)",
	} {
		if err := validateUpdateWebURL(bad); err == nil {
			t.Fatalf("expected web URL reject for %q", bad)
		}
	}
}

func TestV14DownloadRejectsDisallowedURL(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	info := updateInfo{
		Tag:         "1.4",
		AssetName:   "Fawusk-1.4-setup.exe",
		AssetURL:    "http://github.com/14goga1000-create/Fawusk/releases/download/1.4/Fawusk-1.4-setup.exe",
		ChecksumURL: "https://github.com/14goga1000-create/Fawusk/releases/download/1.4/SHA256SUMS.txt",
	}
	if _, err := downloadUpdateInstaller(context.Background(), info, nil); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("expected HTTPS enforcement error, got %v", err)
	}
	info.AssetURL = "https://github.com/x"
	info.ChecksumURL = "https://evil.example/SHA256SUMS.txt"
	if _, err := downloadUpdateInstaller(context.Background(), info, nil); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected host allowlist error, got %v", err)
	}
}

func TestV14DownloadRejectsRedirectToDisallowedHost(t *testing.T) {
	allowTestUpdateHosts(t, "127.0.0.1")
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, "https://evil.example/payload", http.StatusFound)
	}))
	defer srv.Close()
	oldClient := updateDownloadClient
	updateDownloadClient = newUpdateHTTPClient(5 * time.Second)
	defer func() { updateDownloadClient = oldClient }()
	info := updateInfo{
		Tag:         "1.4",
		AssetName:   "Fawusk-1.4-setup.exe",
		AssetURL:    srv.URL + "/asset",
		ChecksumURL: srv.URL + "/SHA256SUMS.txt",
	}
	if _, err := downloadUpdateInstaller(context.Background(), info, nil); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected redirect rejection, got %v", err)
	}
	if hits.Load() == 0 {
		t.Fatal("expected initial request to test server")
	}
}

func TestV14VerifyUpdateInstallerHashRejectsTampering(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "Fawusk-1.4-setup.exe")
	good := []byte("verified installer bytes")
	if err := os.WriteFile(p, good, 0700); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(good)
	want := hex.EncodeToString(sum[:])
	if err := verifyUpdateInstallerHash(p, want); err != nil {
		t.Fatalf("valid installer rejected: %v", err)
	}
	if err := os.WriteFile(p, []byte("tampered installer byte"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := verifyUpdateInstallerHash(p, want); err == nil {
		t.Fatal("tampered installer was accepted")
	}
	if err := verifyUpdateInstallerHash(p, ""); err == nil {
		t.Fatal("empty checksum was accepted")
	}
}

func TestV14UIUpdateInstallRejectsTamperedInstaller(t *testing.T) {
	s := &uiServer{}
	installer := filepath.Join(t.TempDir(), "Fawusk-beta6-linux-x64-installer.run")
	good := []byte("#!/bin/sh\n")
	if err := os.WriteFile(installer, good, 0700); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(good)
	oldLaunch := launchUpdateForServer
	called := false
	launchUpdateForServer = func(string) error { called = true; return nil }
	defer func() { launchUpdateForServer = oldLaunch }()
	s.onQuit = func() {}
	s.upd.mu.Lock()
	s.upd.active = true
	s.upd.phase = "ready"
	s.upd.path = installer
	s.upd.sha = hex.EncodeToString(sum[:])
	s.upd.mu.Unlock()
	if err := os.WriteFile(installer, []byte("#!/bin/sh\n#evil\n"), 0700); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.apiUpdateInstall(rec, httptest.NewRequest(http.MethodPost, "/api/update-install", strings.NewReader("{}")))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for tampered installer, got %d: %s", rec.Code, rec.Body.String())
	}
	if called {
		t.Fatal("launcher must not run for a tampered installer")
	}
}

func TestV14UIServerRejectsForeignHostAndOrigin(t *testing.T) {
	_, ts := uiTestServer(t)
	do := func(method, path, host, origin string) int {
		req, err := http.NewRequest(method, ts.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if host != "" {
			req.Host = host
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}
	if code := do("GET", "/", "", ""); code != http.StatusOK {
		t.Fatalf("loopback host rejected: %d", code)
	}
	if code := do("GET", "/", "localhost", ""); code != http.StatusOK {
		t.Fatalf("localhost host rejected: %d", code)
	}
	if code := do("GET", "/", "evil.example", ""); code != http.StatusMisdirectedRequest {
		t.Fatalf("foreign Host expected 421, got %d", code)
	}
	if code := do("GET", "/", "127.0.0.1.evil.example", ""); code != http.StatusMisdirectedRequest {
		t.Fatalf("DNS rebinding Host expected 421, got %d", code)
	}
	if code := do("GET", "/", "", "http://evil.example"); code != http.StatusForbidden {
		t.Fatalf("foreign Origin expected 403, got %d", code)
	}
	if code := do("GET", "/", "", ts.URL); code != http.StatusOK {
		t.Fatalf("same-origin Origin rejected: %d", code)
	}
}

func TestV14ChildEnvStripsPasswordEnv(t *testing.T) {
	t.Setenv("FAWUSK_PASSWORD", "secret-archive-password")
	t.Setenv("FAWUSK_OUTPUT_PASSWORD", "secret-output-password")
	t.Setenv("FAWUSK_REPORT_PASSWORD", "secret-report-password")
	t.Setenv("FAWUSK_V14_KEEP", "1")
	for _, kv := range childEnvWithoutSecrets() {
		upper := strings.ToUpper(kv)
		for _, name := range []string{"FAWUSK_PASSWORD=", "FAWUSK_OUTPUT_PASSWORD=", "FAWUSK_REPORT_PASSWORD="} {
			if strings.HasPrefix(upper, name) {
				t.Fatalf("secret env leaked to child: %s", kv)
			}
		}
	}
	found := false
	for _, kv := range childEnvWithoutSecrets() {
		if strings.HasPrefix(kv, "FAWUSK_V14_KEEP=") {
			found = true
		}
	}
	if !found {
		t.Fatal("unrelated environment variable was stripped")
	}
}

func TestV14UpdateStateRefusesSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require privileges on Windows")
	}
	dir := t.TempDir()
	t.Setenv("FAWUSK_CONFIG_DIR", dir)
	victim := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(victim, []byte("safe"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "update-state.json")
	if err := os.Symlink(victim, link); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if err := saveUpdateState(updateState{SnoozedUntil: 123}); err == nil {
		t.Fatal("saveUpdateState followed a symlink")
	}
	data, err := os.ReadFile(victim)
	if err != nil || string(data) != "safe" {
		t.Fatalf("symlink target modified: %q %v", data, err)
	}
}
