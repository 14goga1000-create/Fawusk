package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	updateMaxChecksumBytes  = 64 << 10
	updateMaxInstallerBytes = 256 << 20
)

var updateDownloadClient = &http.Client{Timeout: 15 * time.Minute}

type updateProgressFunc func(done, total int64)

func updateURLBaseName(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	raw = strings.TrimRight(raw, "/")
	if i := strings.LastIndexAny(raw, "/\\"); i >= 0 {
		return raw[i+1:]
	}
	return raw
}

func validUpdateAssetName(name string) bool {
	if name == "" || len(name) > 200 || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\:`+"\x00") {
		return false
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func parseUpdateChecksums(data []byte, assetName string) (string, error) {
	if len(data) == 0 || len(data) > updateMaxChecksumBytes {
		return "", errors.New("invalid update checksum file size")
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || len(fields[0]) != 64 {
			continue
		}
		if _, err := hex.DecodeString(fields[0]); err != nil {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if strings.EqualFold(filepath.Base(name), assetName) {
			return strings.ToLower(fields[0]), nil
		}
	}
	return "", fmt.Errorf("checksum for %s not found in SHA256SUMS.txt", assetName)
}

func updateDownloadDir() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "Fawusk", "updates")
}

func updateTagDirName(tag string) string {
	var b strings.Builder
	for _, r := range tag {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	s := strings.Trim(b.String(), ".")
	if s == "" {
		return "latest"
	}
	return s
}

func sha256FileHex(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", n, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func encodeHexBytes(sum []byte) string {
	return hex.EncodeToString(sum)
}

// downloadUpdateInstaller downloads the platform installer for info and verifies
// it against SHA256SUMS.txt from the same GitHub release.
func downloadUpdateInstaller(ctx context.Context, info updateInfo, progress updateProgressFunc) (string, error) {
	if info.AssetURL == "" || info.ChecksumURL == "" {
		return "", errors.New("release has no installer or checksum asset")
	}
	assetName := info.AssetName
	if assetName == "" {
		assetName = updateURLBaseName(info.AssetURL)
	}
	if !validUpdateAssetName(assetName) {
		return "", errors.New("invalid installer file name")
	}
	dir := filepath.Join(updateDownloadDir(), updateTagDirName(info.Tag))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("create update directory: %w", err)
	}
	finalPath := filepath.Join(dir, assetName)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.ChecksumURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Fawusk-Updater")
	resp, err := updateDownloadClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download SHA256SUMS.txt: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download SHA256SUMS.txt: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, updateMaxChecksumBytes+1))
	if err != nil {
		return "", fmt.Errorf("read SHA256SUMS.txt: %w", err)
	}
	wantHash, err := parseUpdateChecksums(data, assetName)
	if err != nil {
		return "", err
	}

	if st, err := os.Stat(finalPath); err == nil && st.Mode().IsRegular() {
		if sum, size, herr := sha256FileHex(finalPath); herr == nil && strings.EqualFold(sum, wantHash) {
			if progress != nil {
				progress(size, size)
			}
			return finalPath, nil
		}
		_ = os.Remove(finalPath)
	}

	req, err = http.NewRequestWithContext(ctx, http.MethodGet, info.AssetURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Fawusk-Updater")
	resp2, err := updateDownloadClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download installer: %w", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download installer: HTTP %d", resp2.StatusCode)
	}
	if resp2.ContentLength > updateMaxInstallerBytes {
		return "", errors.New("installer is too large")
	}
	tmp, err := os.CreateTemp(dir, ".download-*.part")
	if err != nil {
		return "", fmt.Errorf("create temp installer: %w", err)
	}
	tmpPath := tmp.Name()
	keep := false
	defer func() {
		_ = tmp.Close()
		if !keep {
			_ = os.Remove(tmpPath)
		}
	}()
	h := sha256.New()
	buf := make([]byte, 64<<10)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, rerr := resp2.Body.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > updateMaxInstallerBytes {
				return "", errors.New("installer is too large")
			}
			if _, err := tmp.Write(buf[:n]); err != nil {
				return "", fmt.Errorf("write installer: %w", err)
			}
			_, _ = h.Write(buf[:n])
			if progress != nil {
				progress(total, resp2.ContentLength)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", fmt.Errorf("download installer: %w", rerr)
		}
	}
	if err := tmp.Sync(); err != nil {
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	gotHash := encodeHexBytes(h.Sum(nil))
	if !strings.EqualFold(gotHash, wantHash) {
		return "", fmt.Errorf("installer SHA-256 mismatch: got %s", gotHash[:12])
	}
	if err := os.Chmod(tmpPath, 0700); err != nil && !os.IsPermission(err) {
		if !strings.Contains(strings.ToLower(err.Error()), "not supported") {
			return "", err
		}
	}
	if err := os.Remove(finalPath); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return "", fmt.Errorf("finalize installer: %w", err)
	}
	keep = true
	if progress != nil {
		progress(total, total)
	}
	return finalPath, nil
}

func updateDownloadAvailable(info updateInfo) bool {
	return info.AssetURL != "" && info.ChecksumURL != "" && validUpdateAssetName(func() string {
		if info.AssetName != "" {
			return info.AssetName
		}
		return updateURLBaseName(info.AssetURL)
	}())
}
