package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// updateChannel selects which release stream belongs to this build:
// "new-engine" (own engine branch) or "main" (library-based branch).
var updateChannel = "new-engine"

var updateAPIURL = "https://api.github.com/repos/14goga1000-create/Fawusk/releases?per_page=30"

// updateURLPolicy restricts release-provided download/redirect URLs to HTTPS
// on GitHub hosts. Tests replace it with a loopback-only policy.
type updateURLPolicy struct {
	requireHTTPS bool
	allowedHosts map[string]bool
}

var updatePolicy = updateURLPolicy{
	requireHTTPS: true,
	allowedHosts: map[string]bool{
		"api.github.com":                       true,
		"github.com":                           true,
		"objects.githubusercontent.com":        true,
		"release-assets.githubusercontent.com": true,
		"raw.githubusercontent.com":            true,
	},
}

func validateUpdateURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("empty update URL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.Host == "" {
		return errors.New("invalid update URL")
	}
	if u.User != nil {
		return errors.New("update URL must not contain credentials")
	}
	scheme := strings.ToLower(u.Scheme)
	if updatePolicy.requireHTTPS {
		if scheme != "https" {
			return errors.New("update URL must use HTTPS")
		}
	} else if scheme != "https" && scheme != "http" {
		return errors.New("invalid update URL scheme")
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || !updatePolicy.allowedHosts[host] {
		return fmt.Errorf("update URL host not allowed: %s", host)
	}
	return nil
}

func validateUpdateWebURL(raw string) error {
	if err := validateUpdateURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
		return errors.New("update page URL must be on github.com")
	}
	return nil
}

func updateCheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 6 {
		return errors.New("too many update redirects")
	}
	if req.URL == nil {
		return errors.New("invalid update redirect")
	}
	return validateUpdateURL(req.URL.String())
}

func newUpdateHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: updateCheckRedirect}
}

var updateHTTPClient = newUpdateHTTPClient(12 * time.Second)

var updateVersionRE = regexp.MustCompile(`(?i)(alpha|beta|rc)[\s._-]*(\d+)(?:\.(\d+))?`)
var updateStableVersionRE = regexp.MustCompile(`(?i)^v?(\d+)\.(\d+)(?:-main)?$`)

type updateInfo struct {
	Tag         string
	Label       string
	Major       int
	Minor       int
	URL         string
	AssetURL    string
	AssetName   string
	AssetSize   int64
	ChecksumURL string
}

type updateRelease struct {
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	HTMLURL    string `json:"html_url"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
	} `json:"assets"`
}

type updateState struct {
	SnoozedUntil   int64  `json:"snoozed_until"`
	SnoozedVersion string `json:"snoozed_version"`
}

var updateStateMu sync.Mutex

func parseUpdateVersion(s string) (major, minor int, ok bool) {
	if m := updateStableVersionRE.FindStringSubmatch(s); len(m) == 3 {
		a, e1 := strconv.Atoi(m[1])
		b, e2 := strconv.Atoi(m[2])
		if e1 == nil && e2 == nil {
			if a == 0 || a >= 1000 {
				return a, b, true
			}
			return 3000 + a, b, true
		}
	}
	m := updateVersionRE.FindStringSubmatch(s)
	if len(m) < 3 || m[2] == "" {
		return 0, 0, false
	}
	n, err := strconv.Atoi(m[2])
	if err != nil {
		return 0, 0, false
	}
	if strings.EqualFold(m[1], "rc") {
		mi := 0
		if len(m) >= 4 && m[3] != "" {
			mi, err = strconv.Atoi(m[3])
			if err != nil {
				return 0, 0, false
			}
		}
		return 2000 + n, mi, true
	}
	if strings.EqualFold(m[1], "beta") {
		// Any beta ranks above all alphas; beta 1.2 > beta 1.1 via the minor value.
		mi := 0
		if len(m) >= 4 && m[3] != "" {
			var err error
			mi, err = strconv.Atoi(m[3])
			if err != nil {
				return 0, 0, false
			}
		}
		return 1000 + n, mi, true
	}
	if len(m) < 4 || m[3] == "" {
		return 0, 0, false
	}
	mi, err := strconv.Atoi(m[3])
	if err != nil {
		return 0, 0, false
	}
	return n, mi, true
}

func formatUpdateLabel(major, minor int) string {
	if major >= 3000 {
		return fmt.Sprintf("%d.%d", major-3000, minor)
	}
	if major >= 2000 {
		if minor > 0 {
			return fmt.Sprintf("RC %d.%d", major-2000, minor)
		}
		return fmt.Sprintf("RC %d", major-2000)
	}
	if major >= 1000 {
		if minor > 0 {
			return fmt.Sprintf("Beta %d.%d", major-1000, minor)
		}
		return fmt.Sprintf("Beta %d", major-1000)
	}
	return fmt.Sprintf("alpha %d.%d", major, minor)
}

func currentUpdateVersion() (int, int) {
	a, b, _ := parseUpdateVersion(appVersion)
	return a, b
}

func versionNewer(aMajor, aMinor, bMajor, bMinor int) bool {
	if aMajor != bMajor {
		return aMajor > bMajor
	}
	return aMinor > bMinor
}

func releaseMatchesChannel(tag, channel string) bool {
	isMain := strings.Contains(strings.ToLower(tag), "-main")
	if channel == "main" {
		return isMain
	}
	return !isMain
}

func updateStatePath() (string, error) {
	dir := os.Getenv("FAWUSK_CONFIG_DIR")
	if dir == "" {
		var e error
		dir, e = os.UserConfigDir()
		if e != nil {
			return "", e
		}
		dir = filepath.Join(dir, "Fawusk")
	}
	return filepath.Join(dir, "update-state.json"), nil
}

func loadUpdateState() updateState {
	updateStateMu.Lock()
	defer updateStateMu.Unlock()
	return loadUpdateStateLocked()
}

func loadUpdateStateLocked() updateState {
	var st updateState
	p, e := updateStatePath()
	if e != nil {
		return st
	}
	info, e := os.Lstat(p)
	if e != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 2048 {
		return st
	}
	f, e := os.Open(p)
	if e != nil {
		return st
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 2049))
	if e != nil || len(raw) > 2048 {
		return st
	}
	_ = json.Unmarshal(raw, &st)
	return st
}

func saveUpdateState(st updateState) error {
	updateStateMu.Lock()
	defer updateStateMu.Unlock()
	p, e := updateStatePath()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	if info, lerr := os.Lstat(p); lerr == nil && !info.Mode().IsRegular() {
		return errors.New("update state path is not a regular file")
	}
	raw, e := json.Marshal(st)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".update-state-*.tmp")
	if e != nil {
		return e
	}
	tmp := f.Name()
	keep := false
	defer func() {
		_ = f.Close()
		if !keep {
			_ = os.Remove(tmp)
		}
	}()
	if e = f.Chmod(0600); e != nil {
		return e
	}
	if _, e = f.Write(raw); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	if e = os.Rename(tmp, p); e != nil {
		return e
	}
	keep = true
	return nil
}

// shouldPromptUpdate reports whether the update prompt should be shown now.
// A deferred ("Later") version is hidden for 3 days; a newer release than the
// deferred one prompts immediately even inside that window.
func shouldPromptUpdate(now time.Time, info updateInfo, st updateState) bool {
	if st.SnoozedUntil == 0 {
		return true
	}
	if now.Unix() >= st.SnoozedUntil {
		return true
	}
	var smaj, smin int
	if a, b, ok := parseUpdateVersion(st.SnoozedVersion); ok {
		smaj, smin = a, b
	} else if m := regexp.MustCompile(`^(\d+)\.(\d+)$`).FindStringSubmatch(st.SnoozedVersion); len(m) == 3 {
		smaj, _ = strconv.Atoi(m[1])
		smin, _ = strconv.Atoi(m[2])
	}
	if versionNewer(info.Major, info.Minor, smaj, smin) {
		return true
	}
	if smaj == 0 && smin == 0 && st.SnoozedVersion != "" && st.SnoozedVersion != info.Tag {
		return true
	}
	return false
}

func updateSnoozeKey(info updateInfo) string {
	if info.Major >= 3000 {
		if info.Label != "" {
			return info.Label
		}
		return formatUpdateLabel(info.Major, info.Minor)
	}
	return fmt.Sprintf("%d.%d", info.Major, info.Minor)
}

func snoozeUpdate(now time.Time, info updateInfo) error {
	return saveUpdateState(updateState{
		SnoozedUntil:   now.Add(72 * time.Hour).Unix(),
		SnoozedVersion: updateSnoozeKey(info),
	})
}

func fetchLatestRelease(ctx context.Context) ([]updateRelease, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, updateAPIURL, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Fawusk-UpdateCheck/"+strings.ReplaceAll(appVersion, " ", "-"))
	resp, e := updateHTTPClient.Do(req)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API: HTTP %d", resp.StatusCode)
	}
	body, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if e != nil {
		return nil, e
	}
	var rels []updateRelease
	if e = json.Unmarshal(body, &rels); e != nil {
		return nil, e
	}
	return rels, nil
}

// checkLatestUpdate returns the newest matching release if it is newer than
// the running build. ok is false when already up to date.
func checkLatestUpdate(ctx context.Context) (info updateInfo, ok bool, err error) {
	rels, err := fetchLatestRelease(ctx)
	if err != nil {
		return updateInfo{}, false, err
	}
	curMaj, curMin := currentUpdateVersion()
	var best updateInfo
	for _, r := range rels {
		if r.Draft || !releaseMatchesChannel(r.TagName, updateChannel) {
			continue
		}
		maj, min, good := parseUpdateVersion(r.TagName)
		if !good {
			maj, min, good = parseUpdateVersion(r.Name)
		}
		if !good {
			continue
		}
		if !versionNewer(maj, min, curMaj, curMin) {
			continue
		}
		if validateUpdateWebURL(r.HTMLURL) != nil {
			continue
		}
		if best.Tag == "" || versionNewer(maj, min, best.Major, best.Minor) {
			best = updateInfo{
				Tag:   r.TagName,
				Label: formatUpdateLabel(maj, min),
				Major: maj,
				Minor: min,
				URL:   r.HTMLURL,
			}
			for _, a := range r.Assets {
				if validateUpdateURL(a.BrowserDownloadURL) != nil {
					continue
				}
				lname := strings.ToLower(a.Name)
				if lname == "sha256sums.txt" {
					best.ChecksumURL = a.BrowserDownloadURL
					continue
				}
				if strings.Contains(lname, "cli") {
					continue
				}
				pick := false
				if runtime.GOOS == "windows" {
					pick = strings.HasSuffix(lname, "-setup.exe")
				} else {
					pick = strings.HasSuffix(lname, "-installer.run")
				}
				if pick && validUpdateAssetName(a.Name) {
					best.AssetURL = a.BrowserDownloadURL
					best.AssetName = a.Name
					best.AssetSize = a.Size
				}
			}
			_ = min
		}
	}
	if best.Tag == "" {
		return updateInfo{}, false, nil
	}
	return best, true, nil
}

// updateCheckResponse builds the JSON payload for /api/update-check.
func updateCheckResponse(startup bool) map[string]any {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	info, ok, err := checkLatestUpdate(ctx)
	res := map[string]any{"ok": true, "current": appVersion, "available": false, "prompt": false, "error": ""}
	if err != nil {
		res["error"] = err.Error()
		return res
	}
	if ok {
		res["available"] = true
		res["label"] = info.Label
		res["tag"] = info.Tag
		res["url"] = info.URL
		res["can_install"] = updateDownloadAvailable(info)
		res["asset_name"] = info.AssetName
		res["asset_size"] = info.AssetSize
		if startup {
			res["prompt"] = shouldPromptUpdate(time.Now(), info, loadUpdateState())
		}
	}
	return res
}

// apiSnoozeUpdate stores a 3-day snooze for the given version label.
func apiSnoozeUpdate(version string) error {
	version = strings.TrimSpace(version)
	if version == "" {
		return errors.New("version is required")
	}
	maj, min, ok := parseUpdateVersion(version)
	if !ok {
		return errors.New("invalid update version")
	}
	return snoozeUpdate(time.Now(), updateInfo{Tag: version, Major: maj, Minor: min})
}
