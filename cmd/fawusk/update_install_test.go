package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

func TestParseUpdateChecksums(t *testing.T) {
	data := []byte("# comment\n\n" + strings.Repeat("A", 64) + "  Fawusk-beta6-setup.exe\n" + strings.Repeat("b", 64) + " *other.bin\n")
	got, err := parseUpdateChecksums(data, "Fawusk-beta6-setup.exe")
	if err != nil {
		t.Fatal(err)
	}
	if got != strings.Repeat("a", 64) {
		t.Fatalf("unexpected hash %q", got)
	}
	if _, err := parseUpdateChecksums(data, "missing.exe"); err == nil {
		t.Fatal("expected missing checksum error")
	}
	if _, err := parseUpdateChecksums([]byte("not a checksum file"), "x.exe"); err == nil {
		t.Fatal("expected invalid file error")
	}
}

func TestValidUpdateAssetName(t *testing.T) {
	for _, good := range []string{"Fawusk-beta6-setup.exe", "Fawusk-beta6-linux-x64-installer.run"} {
		if !validUpdateAssetName(good) {
			t.Fatalf("%q should be valid", good)
		}
	}
	for _, bad := range []string{"", ".", "..", "../x.exe", `a\b.exe`, "a/b.exe", "x:y.exe", "a\x00b", ".hidden", `a"b.exe`, "a%b.exe", "a&b.exe", "a b.exe"} {
		if validUpdateAssetName(bad) {
			t.Fatalf("%q should be invalid", bad)
		}
	}
}

func allowTestUpdateHosts(t *testing.T, hosts ...string) {
	t.Helper()
	old := updatePolicy
	pol := updateURLPolicy{requireHTTPS: false, allowedHosts: map[string]bool{}}
	for _, h := range hosts {
		pol.allowedHosts[h] = true
	}
	updatePolicy = pol
	t.Cleanup(func() { updatePolicy = old })
}

func TestDownloadUpdateInstaller(t *testing.T) {
	allowTestUpdateHosts(t, "127.0.0.1")
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	payload := []byte(strings.Repeat("fawusk-update-payload-", 4096))
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])
	var assetHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/SHA256SUMS.txt":
			_, _ = w.Write([]byte(sumHex + "  Fawusk-beta6-setup.exe\n"))
		case "/Fawusk-beta6-setup.exe":
			assetHits.Add(1)
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	info := updateInfo{
		Tag:         "beta6",
		Label:       "Beta 6",
		URL:         "https://example.invalid/release",
		AssetURL:    srv.URL + "/Fawusk-beta6-setup.exe",
		AssetName:   "Fawusk-beta6-setup.exe",
		ChecksumURL: srv.URL + "/SHA256SUMS.txt",
	}
	var lastDone, lastTotal int64
	path, err := downloadUpdateInstaller(context.Background(), info, func(done, total int64) {
		lastDone, lastTotal = done, total
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatal("downloaded payload mismatch")
	}
	if lastDone != int64(len(payload)) || lastTotal != int64(len(payload)) && lastTotal != 0 {
		t.Fatalf("unexpected progress %d/%d", lastDone, lastTotal)
	}
	if assetHits.Load() != 1 {
		t.Fatalf("expected 1 asset download, got %d", assetHits.Load())
	}
	// A second call should reuse the verified cached file without re-downloading.
	path2, err := downloadUpdateInstaller(context.Background(), info, nil)
	if err != nil || path2 != path {
		t.Fatalf("cache reuse failed: %v %q", err, path2)
	}
	if assetHits.Load() != 1 {
		t.Fatalf("expected cached file reuse, hits=%d", assetHits.Load())
	}
}

func TestDownloadUpdateInstallerRejectsChecksumMismatch(t *testing.T) {
	allowTestUpdateHosts(t, "127.0.0.1")
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/SHA256SUMS.txt":
			_, _ = w.Write([]byte(strings.Repeat("0", 64) + "  Fawusk-beta6-setup.exe\n"))
		case "/Fawusk-beta6-setup.exe":
			_, _ = w.Write([]byte("corrupted payload"))
		}
	}))
	defer srv.Close()
	info := updateInfo{
		Tag: "beta6", AssetName: "Fawusk-beta6-setup.exe",
		AssetURL: srv.URL + "/Fawusk-beta6-setup.exe", ChecksumURL: srv.URL + "/SHA256SUMS.txt",
	}
	if path, err := downloadUpdateInstaller(context.Background(), info, nil); err == nil || path != "" {
		t.Fatalf("expected checksum error, got %q", path)
	}
}

func TestCheckLatestUpdateSelectsInstallerAndChecksum(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"tag_name":"1.7","name":"Fawusk 1.7","html_url":"https://github.com/14goga1000-create/Fawusk/releases/tag/1.7","draft":false,"prerelease":true,"assets":[` +
			`{"name":"Fawusk-1.7.exe","browser_download_url":"https://github.com/14goga1000-create/Fawusk/releases/download/1.7/Fawusk-1.7.exe","size":100},` +
			`{"name":"Fawusk-1.7-setup.exe","browser_download_url":"https://github.com/14goga1000-create/Fawusk/releases/download/1.7/Fawusk-1.7-setup.exe","size":321},` +
			`{"name":"Fawusk-1.7-linux-x64-installer.run","browser_download_url":"https://github.com/14goga1000-create/Fawusk/releases/download/1.7/Fawusk-1.7-linux-x64-installer.run","size":654},` +
			`{"name":"Fawusk-cli-1.7.exe","browser_download_url":"https://github.com/14goga1000-create/Fawusk/releases/download/1.7/Fawusk-cli-1.7.exe","size":111},` +
			`{"name":"SHA256SUMS.txt","browser_download_url":"https://github.com/14goga1000-create/Fawusk/releases/download/1.7/SHA256SUMS.txt","size":371}` +
			`]}]`))
	}))
	defer srv.Close()
	oldURL := updateAPIURL
	updateAPIURL = srv.URL
	defer func() { updateAPIURL = oldURL }()
	info, ok, err := checkLatestUpdate(context.Background())
	if err != nil || !ok {
		t.Fatalf("checkLatestUpdate ok=%v err=%v", ok, err)
	}
	if info.Tag != "1.7" || info.Label != "1.7" {
		t.Fatalf("unexpected info %+v", info)
	}
	if runtime.GOOS == "windows" {
		if info.AssetName != "Fawusk-1.7-setup.exe" || info.AssetSize != 321 {
			t.Fatalf("windows asset %+v", info)
		}
	} else {
		if info.AssetName != "Fawusk-1.7-linux-x64-installer.run" || info.AssetSize != 654 {
			t.Fatalf("linux asset %+v", info)
		}
	}
	if info.ChecksumURL != "https://github.com/14goga1000-create/Fawusk/releases/download/1.7/SHA256SUMS.txt" || !updateDownloadAvailable(info) {
		t.Fatalf("checksum/download not configured: %+v", info)
	}
}

func TestUIUpdateInstallRequiresReadyState(t *testing.T) {
	s := &uiServer{}
	rec := httptest.NewRecorder()
	s.apiUpdateInstall(rec, httptest.NewRequest(http.MethodPost, "/api/update-install", strings.NewReader("{}")))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d", rec.Code)
	}
}

func TestUIUpdateInstallLaunchesInstaller(t *testing.T) {
	s := &uiServer{}
	installer := filepath.Join(t.TempDir(), "Fawusk-beta6-linux-x64-installer.run")
	payload := []byte("#!/bin/sh\n")
	if err := os.WriteFile(installer, payload, 0700); err != nil {
		t.Fatal(err)
	}
	sha := sha256.Sum256(payload)
	installerSHA := hex.EncodeToString(sha[:])
	oldLaunch := launchUpdateForServer
	var launched string
	launchUpdateForServer = func(p string) error {
		launched = p
		return nil
	}
	defer func() { launchUpdateForServer = oldLaunch }()
	var quit atomic.Bool
	s.onQuit = func() { quit.Store(true) }
	s.upd.mu.Lock()
	s.upd.active = true
	s.upd.phase = "ready"
	s.upd.label = "Beta 6"
	s.upd.path = installer
	s.upd.sha = installerSHA
	s.upd.percent = 100
	s.upd.mu.Unlock()

	rec := httptest.NewRecorder()
	s.apiUpdateInstall(rec, httptest.NewRequest(http.MethodPost, "/api/update-install", strings.NewReader("{}")))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["ok"] != true || resp["closing"] != true {
		t.Fatalf("unexpected response %v", resp)
	}
	if launched != installer {
		t.Fatalf("launcher got %q", launched)
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for !quit.Load() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !quit.Load() {
		t.Fatal("expected onQuit to be called")
	}
	if snap := s.updateSnapshot(); snap["phase"] != "installing" {
		t.Fatalf("unexpected phase %v", snap["phase"])
	}
}
