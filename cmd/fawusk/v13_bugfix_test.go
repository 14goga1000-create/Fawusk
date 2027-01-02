package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV13CLITotalOnlyExtractLimit(t *testing.T) {
	specs := []cliFlag{
		{name: "max-total-mb", hasValue: true},
		{name: "max-entry-mb", hasValue: true},
		{name: "max-files", hasValue: true},
		{name: "max-depth", hasValue: true},
	}
	p, err := parseCLIFlags([]string{"--max-total-mb", "1"}, specs)
	if err != nil {
		t.Fatal(err)
	}
	lim, err := cliParseExtractLimits(p)
	if err != nil {
		t.Fatalf("--max-total-mb alone rejected: %v", err)
	}
	if lim.MaxTotalBytes != 1<<20 || lim.MaxEntryBytes > lim.MaxTotalBytes {
		t.Fatalf("unexpected limits: %+v", lim)
	}
	p, err = parseCLIFlags([]string{"--max-total-mb", "1", "--max-entry-mb", "2"}, specs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cliParseExtractLimits(p); err == nil {
		t.Fatal("explicit entry > total accepted")
	}
}

func TestV13CLIConvertEmptyTargetRejected(t *testing.T) {
	code, _, errOut := cliTestRun("convert", "--to=", "a.zip", "b.faw")
	if code == cliExitOK || !strings.Contains(errOut, "--to requires a format") {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	code, _, errOut = cliTestRun("convert", "--format", "", "a.zip", "b.faw")
	if code == cliExitOK || !strings.Contains(errOut, "--to requires a format") {
		t.Fatalf("format empty: code=%d stderr=%q", code, errOut)
	}
	code, _, errOut = cliTestRun("convert", "--to", "zip", "--output-password", "x", "a.faw", "b.zip")
	if code == cliExitOK || !strings.Contains(errOut, "--output-password is supported only") {
		t.Fatalf("output-password on zip: code=%d stderr=%q", code, errOut)
	}
}

func TestV13CLIUpdateAddSourceWithEquals(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "lot.txt")
	if err := os.WriteFile(src, []byte("hello\n"), 0600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "base.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--level", "1", "--codec", "store", "--quiet", "-o", archive, src); code != cliExitOK {
		t.Fatalf("pack: %d %s", code, errOut)
	}
	eqFile := filepath.Join(dir, "data=part.txt")
	if err := os.WriteFile(eqFile, []byte("eq\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := cliTestRun("update", "--quiet", "--add", eqFile, archive); code != cliExitOK {
		t.Fatalf("update --add path with '=': %d %s", code, errOut)
	}
	code, out, errOut := cliTestRun("list", archive)
	if code != cliExitOK || !strings.Contains(out, "data=part.txt") {
		t.Fatalf("list: %d out=%q err=%q", code, out, errOut)
	}
	if code, _, errOut := cliTestRun("verify", archive); code != cliExitOK {
		t.Fatalf("verify: %d %s", code, errOut)
	}
}

func TestV13UpdateSnoozeRejectsInvalidVersion(t *testing.T) {
	t.Setenv("FAWUSK_CONFIG_DIR", t.TempDir())
	if err := apiSnoozeUpdate("not-a-version"); err == nil {
		t.Fatal("apiSnoozeUpdate accepted invalid version")
	}
	s, ts := uiTestServer(t)
	resp, b := uiAuthedRaw(t, s, ts.URL, "POST", "/api/update-snooze", `{"version":"garbage"}`)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid snooze status=%d body=%s", resp.StatusCode, b)
	}
	resp, b = uiAuthedRaw(t, s, ts.URL, "POST", "/api/update-snooze", `{"version":"Beta 1.1"}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("valid snooze status=%d body=%s", resp.StatusCode, b)
	}
	resp, b = uiAuthedRaw(t, s, ts.URL, "POST", "/api/update-snooze", `{"version":"v1.2"}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), `"ok":true`) {
		t.Fatalf("stable snooze status=%d body=%s", resp.StatusCode, b)
	}
}

func TestV13DownloadChecksumsUseDownloadClient(t *testing.T) {
	allowTestUpdateHosts(t, "127.0.0.1")
	payload := []byte("installer-bytes")
	sum := sha256.Sum256(payload)
	asset := "Fawusk-9.9-setup.exe"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/SHA256SUMS.txt":
			fmt.Fprintf(w, "%s  %s\n", hex.EncodeToString(sum[:]), asset)
		case "/asset":
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	oldHTTP, oldDownload := updateHTTPClient, updateDownloadClient
	defer func() { updateHTTPClient, updateDownloadClient = oldHTTP, oldDownload }()
	updateHTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("metadata client must not be used for downloads")
	})}
	updateDownloadClient = srv.Client()
	cacheDir := t.TempDir()
	t.Setenv("FAWUSK_CONFIG_DIR", t.TempDir())
	t.Setenv("LOCALAPPDATA", cacheDir)
	t.Setenv("XDG_CACHE_HOME", cacheDir)
	info := updateInfo{
		Tag:         "v9.9-v13-test",
		Major:       3009,
		Minor:       9,
		AssetURL:    srv.URL + "/asset",
		AssetName:   asset,
		ChecksumURL: srv.URL + "/SHA256SUMS.txt",
	}
	path, err := downloadUpdateInstaller(context.Background(), info, nil)
	if err != nil {
		t.Fatalf("download failed through download client: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("downloaded payload mismatch: %v %q", err, got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestV13WhatsNewStateBOMAndSize(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAWUSK_CONFIG_DIR", dir)
	p := filepath.Join(dir, "whats-new.json")
	bom := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"version":"`+appVersion+`"}`)...)
	if err := os.WriteFile(p, bom, 0600); err != nil {
		t.Fatal(err)
	}
	if shouldShowWhatsNew() {
		t.Fatal("UTF-8 BOM state file treated as stale")
	}
	oversize := []byte(`{"version":"` + appVersion + `"}` + strings.Repeat(" ", whatsNewStateMaxBytes))
	if err := os.WriteFile(p, oversize, 0600); err != nil {
		t.Fatal(err)
	}
	if !shouldShowWhatsNew() {
		t.Fatal("oversized state file was read as current")
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	if !shouldShowWhatsNew() {
		t.Fatal("non-regular state path treated as current")
	}
}

func TestV13ManagerStoreSkipsOversizeFileWithoutReadingAll(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "manager.json")
	big := make([]byte, managerStoreMaxBytes+64)
	if err := os.WriteFile(p, big, 0600); err != nil {
		t.Fatal(err)
	}
	if got := loadArchiveManagerAt(p).List(); len(got) != 0 {
		t.Fatalf("oversize store accepted: %#v", got)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0700); err != nil {
		t.Fatal(err)
	}
	if got := loadArchiveManagerAt(p).List(); len(got) != 0 {
		t.Fatalf("directory store accepted: %#v", got)
	}
}
