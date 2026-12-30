package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fawusk/security/fawsecurity"
)

func encReportFixture() *avResult {
	return &avResult{
		Engine:          "CustomAV Faw Edition",
		Version:         "0.5.1",
		Verdict:         "NO POSITIVE MALWARE INDICATORS",
		ArchiveSHA256:   strings.Repeat("ab", 32),
		ArchiveSize:     12345,
		ContainerFormat: "faw",
		FormatVersion:   3,
		ScanScope:       "all_entries",
		ScanComplete:    true,
		IntegrityOK:     true,
		CheckedAt:       "2026-12-18T23:30:00Z",
		Complete:        true,
		Findings: []avFinding{{
			Severity: "low", Rule: "REPORT_TEST_RULE", Path: "папка/заметка.txt",
			Detail: "секретная строка-маркер", Category: "review", Points: 3,
		}},
		Files: []avFile{{
			Path: "папка/заметка.txt", Size: 12, SHA256: strings.Repeat("cd", 32),
			State: "clear", Entry: "папка/заметка.txt", ContainerFormat: "faw",
			ScanComplete: true, Complete: true, Verdict: "no_positive_indicators",
		}},
		Limitations: []string{"test limitation"},
	}
}

func encEqualReports(t *testing.T, want, got *avResult) {
	t.Helper()
	a, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("report changed after encryption round-trip")
	}
}

func TestEncryptedReportRoundTrip(t *testing.T) {
	report := encReportFixture()
	password := []byte("correct horse battery staple")
	plain, err := avReportPlainJSON(report)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := sealAVReport(report, password)
	if err != nil {
		t.Fatal(err)
	}
	if !isAVReportEnvelope(blob) || !bytes.HasPrefix(blob, []byte(avReportMagic)) {
		t.Fatal("missing FAWSEC1 envelope")
	}
	if len(blob) != len(plain)+avReportEnvelopeHeader+avReportEnvelopeTag {
		t.Fatal("unexpected envelope size", len(blob), len(plain))
	}
	for _, secret := range [][]byte{password, []byte("секретная строка-маркер"), []byte("REPORT_TEST_RULE"), []byte("CustomAV Faw Edition")} {
		if bytes.Contains(blob, secret) {
			t.Fatal("plaintext leaked into envelope:", string(secret))
		}
	}
	got, err := decryptAVReport(blob, password)
	if err != nil {
		t.Fatal(err)
	}
	encEqualReports(t, report, &got)

	blob2, err := sealAVReport(report, password)
	if err != nil || bytes.Equal(blob, blob2) {
		t.Fatal("salt/nonce reused between seals")
	}
	if _, err = decryptAVReport(blob, []byte("wrong password 123")); !errors.Is(err, errAVReportDecrypt) {
		t.Fatal("wrong password accepted", err)
	}
	tampered := append([]byte(nil), blob...)
	tampered[len(tampered)-1] ^= 1
	if _, err = decryptAVReport(tampered, password); !errors.Is(err, errAVReportDecrypt) {
		t.Fatal("tampered tag accepted", err)
	}
	tampered = append([]byte(nil), blob...)
	tampered[9] ^= 1
	if _, err = decryptAVReport(tampered, password); !errors.Is(err, errAVReportDecrypt) {
		t.Fatal("tampered salt accepted", err)
	}
	if _, err = decryptAVReport(blob[:len(blob)-1], password); !errors.Is(err, errAVReportDecrypt) {
		t.Fatal("truncated envelope accepted", err)
	}
	for _, bad := range [][]byte{nil, []byte("hello"), blob[:20], []byte(`{"engine":"CustomAV","verdict":"x"}`)} {
		if _, err = decryptAVReport(bad, password); !errors.Is(err, errAVReportNotEnvelope) {
			t.Fatal("non-envelope accepted", len(bad), err)
		}
	}
	if _, err = decryptAVReport(blob, nil); !errors.Is(err, errAVReportEmptyPass) {
		t.Fatal("empty open password accepted", err)
	}
}

func TestEncryptedReportPasswordPolicy(t *testing.T) {
	report := encReportFixture()
	if _, err := sealAVReport(nil, []byte("long enough password")); !errors.Is(err, errAVReportMissing) {
		t.Fatal("nil report accepted", err)
	}
	if _, err := sealAVReport(report, nil); !errors.Is(err, errAVReportEmptyPass) {
		t.Fatal("empty password accepted", err)
	}
	if _, err := sealAVReport(report, []byte("short")); !errors.Is(err, errAVReportShortPass) {
		t.Fatal("short password accepted", err)
	}
	// Policy is in characters, not bytes: 8 Cyrillic letters are 16 UTF-8 bytes.
	if _, err := sealAVReport(report, []byte("пароль12")); err != nil {
		t.Fatal("8-character password rejected", err)
	}
	if _, err := sealAVReport(report, []byte("семьбз")); !errors.Is(err, errAVReportShortPass) {
		t.Fatal("7-character password accepted", err)
	}
	if _, err := sealAVReport(report, bytes.Repeat([]byte("a"), avReportMaxPasswordLen+1)); !errors.Is(err, errAVReportLongPass) {
		t.Fatal("oversized password accepted", err)
	}
	// Existing envelopes sealed elsewhere (even with a shorter password)
	// remain readable because opening does not apply the new-password policy.
	plain, err := avReportPlainJSON(report)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := fawsecurity.Seal(plain, []byte("pass"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := decryptAVReport(legacy, []byte("pass"))
	if err != nil {
		t.Fatal("wire-compatible envelope rejected", err)
	}
	encEqualReports(t, report, &got)
}

func TestEncryptedReportRejectsNonReportPayload(t *testing.T) {
	password := []byte("long enough password")
	for _, payload := range []string{`{"hello":"world"}`, `[1,2,3]`, `not json`, `{"engine":"CustomAV"}`, `{"verdict":"x"}`, `{}`} {
		blob, err := fawsecurity.Seal([]byte(payload), password)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = decryptAVReport(blob, password); !errors.Is(err, errAVReportNotReport) {
			t.Fatal("non-report payload accepted:", payload, err)
		}
	}
}

func TestEncryptedReportErrorTextLocalization(t *testing.T) {
	old := currentSettings()
	defer settingsValue.Store(&old)
	s := defaultSettings()
	s.Language = "EN"
	settingsValue.Store(&s)
	if got := avReportErrorText(errAVReportDecrypt); got != "Wrong password or the report file is corrupted." {
		t.Fatal(got)
	}
	if got := avReportErrorText(errAVReportShortPass); !strings.Contains(got, "at least 8 characters") {
		t.Fatal(got)
	}
	if got := avReportErrorText(errAVReportExists); !strings.Contains(got, "already exists") {
		t.Fatal(got)
	}
	// CLI diagnostics stay stable English regardless of UI language.
	s.Language = "RU"
	settingsValue.Store(&s)
	if got := avReportErrorText(errAVReportDecrypt); got != "Неверный пароль или файл отчёта повреждён." {
		t.Fatal(got)
	}
	if got := avReportCLIError(errAVReportDecrypt); !strings.Contains(got, "wrong password or corrupted file") {
		t.Fatal(got)
	}
}

func TestEncryptedReportFiles(t *testing.T) {
	report := encReportFixture()
	password := []byte("file password 123")
	dir := t.TempDir()
	path := filepath.Join(dir, "Fawusk-CustomAV-report.fawsec")
	if err := saveEncryptedAVReportFile(path, report, []byte("short")); !errors.Is(err, errAVReportShortPass) {
		t.Fatal("weak password saved", err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("file created for rejected password")
	}
	if err := saveEncryptedAVReportFile(path, report, password); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !isAVReportEnvelope(raw) || bytes.Contains(raw, password) || bytes.Contains(raw, []byte("секретная строка-маркер")) {
		t.Fatal("bad or leaking saved envelope")
	}
	if err = saveEncryptedAVReportFile(path, report, password); !errors.Is(err, errAVReportExists) {
		t.Fatal("existing report overwritten", err)
	}
	got, err := readEncryptedAVReportFile(path, password)
	if err != nil {
		t.Fatal(err)
	}
	encEqualReports(t, report, &got)
	if _, err = readEncryptedAVReportFile(path, []byte("wrong password 123")); !errors.Is(err, errAVReportDecrypt) {
		t.Fatal("wrong password opened file", err)
	}
	if _, err = readEncryptedAVReportFile(filepath.Join(dir, "missing.fawsec"), password); !errors.Is(err, errAVReportRead) {
		t.Fatal("missing file error", err)
	}
	notEnvelope := filepath.Join(dir, "other.fawsec")
	if err = os.WriteFile(notEnvelope, []byte("plain text, not an envelope"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = readEncryptedAVReportFile(notEnvelope, password); !errors.Is(err, errAVReportNotEnvelope) {
		t.Fatal("non-envelope file accepted", err)
	}
	huge := filepath.Join(dir, "huge.fawsec")
	if err = os.WriteFile(huge, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Truncate(huge, avReportEnvelopeMax+1); err != nil {
		t.Fatal(err)
	}
	if _, err = readAVReportEnvelopeFile(huge); !errors.Is(err, errAVReportTooLarge) {
		t.Fatal("oversized envelope read", err)
	}
}

// encCapture replaces stdout/stderr for the duration of fn and returns both.
// Only suitable for small outputs (pipe buffer is limited).
func encCapture(t *testing.T, fn func()) (string, string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	ro, wo, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	re, we, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = wo, we
	defer func() { os.Stdout, os.Stderr = oldOut, oldErr }()
	fn()
	wo.Close()
	we.Close()
	var out, eb bytes.Buffer
	_, _ = io.Copy(&out, ro)
	_, _ = io.Copy(&eb, re)
	ro.Close()
	re.Close()
	return out.String(), eb.String()
}

func encWithStdin(t *testing.T, data []byte, fn func()) {
	t.Helper()
	old := os.Stdin
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	// Write from a goroutine: test data can exceed the OS pipe buffer, so a
	// synchronous Write before fn() would deadlock.
	done := make(chan error, 1)
	go func() {
		_, werr := w.Write(data)
		w.Close()
		done <- werr
	}()
	os.Stdin = r
	defer func() {
		os.Stdin = old
		r.Close()
		if werr := <-done; werr != nil {
			t.Errorf("stdin writer: %v", werr)
		}
	}()
	fn()
}

func TestEncryptedReportCLI(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "sample.zip")
	if err := os.WriteFile(archive, avZipBytes(t, "notes.txt", []byte("ordinary")), 0600); err != nil {
		t.Fatal(err)
	}
	encrypted := filepath.Join(root, "report.fawsec")
	plain := filepath.Join(root, "report.json")
	password := "cli password 123"

	// Ordinary JSON export is still the default and has no envelope magic.
	t.Setenv(avReportPasswordEnv, "")
	if code := runAVCLI([]string{"--scan-customav", archive, "--report", plain}); code != 0 {
		t.Fatal("json export code", code)
	}
	plainBytes, err := os.ReadFile(plain)
	if err != nil || !json.Valid(plainBytes) || bytes.HasPrefix(plainBytes, []byte(avReportMagic)) {
		t.Fatal("ordinary JSON export changed", err)
	}
	var plainReport avResult
	if err = json.Unmarshal(plainBytes, &plainReport); err != nil || !plainReport.ScanComplete {
		t.Fatal("ordinary JSON report unreadable", err)
	}

	// Encrypted export via environment variable.
	t.Setenv(avReportPasswordEnv, password)
	if code := runAVCLI([]string{"--scan-customav", archive, "--report", encrypted, "--report-encrypted"}); code != 0 {
		t.Fatal("encrypted export code", code)
	}
	raw, err := os.ReadFile(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	if !isAVReportEnvelope(raw) || bytes.Contains(raw, []byte(password)) || bytes.Contains(raw, []byte(`"engine"`)) {
		t.Fatal("encrypted report is not a sealed envelope")
	}
	rep, err := readEncryptedAVReportFile(encrypted, []byte(password))
	if err != nil || !rep.ScanComplete || rep.ArchiveSHA256 != plainReport.ArchiveSHA256 {
		t.Fatal("encrypted report content mismatch", err)
	}
	if code := runAVCLI([]string{"--scan-customav", archive, "--report", encrypted, "--report-encrypted"}); code != 3 {
		t.Fatal("encrypted report overwritten", code)
	}

	// Missing, short and oversized passwords fail without leaving a file.
	t.Setenv(avReportPasswordEnv, "")
	missing := filepath.Join(root, "missing.fawsec")
	if code := runAVCLI([]string{"--scan-customav", archive, "--report", missing, "--report-encrypted"}); code != 64 {
		t.Fatal("missing password code", code)
	}
	t.Setenv(avReportPasswordEnv, "short")
	weak := filepath.Join(root, "weak.fawsec")
	if code := runAVCLI([]string{"--scan-customav", archive, "--report", weak, "--report-encrypted"}); code != 3 {
		t.Fatal("weak password code", code)
	}
	if _, err = os.Lstat(weak); !os.IsNotExist(err) {
		t.Fatal("weak password left a file")
	}

	// Decrypt CLI via environment variable.
	t.Setenv(avReportPasswordEnv, password)
	var code int
	out, errOut := encCapture(t, func() {
		code = runDecryptReportCLI([]string{"--decrypt-report", encrypted})
	})
	if code != 0 || errOut != "" {
		t.Fatal("decrypt env", code, errOut)
	}
	var decoded avResult
	if err = json.Unmarshal([]byte(out), &decoded); err != nil || decoded.ArchiveSHA256 != plainReport.ArchiveSHA256 || !decoded.ScanComplete {
		t.Fatal("decrypted stdout mismatch", err)
	}

	// Decrypt CLI via stdin: only the line terminator is trimmed.
	t.Setenv(avReportPasswordEnv, "")
	encWithStdin(t, []byte(password+"\r\n"), func() {
		out, errOut = encCapture(t, func() {
			code = runDecryptReportCLI([]string{"--decrypt-report", encrypted, "--report-password-stdin"})
		})
	})
	if code != 0 || errOut != "" {
		t.Fatal("decrypt stdin", code, errOut)
	}
	if err = json.Unmarshal([]byte(out), &decoded); err != nil || decoded.ArchiveSHA256 != plainReport.ArchiveSHA256 {
		t.Fatal("decrypted stdin mismatch", err)
	}

	// Wrong password and corrupted container give clear errors and no JSON.
	t.Setenv(avReportPasswordEnv, "wrong password 123")
	out, errOut = encCapture(t, func() {
		code = runDecryptReportCLI([]string{"--decrypt-report", encrypted})
	})
	if code != 3 || out != "" || !strings.Contains(errOut, "wrong password or corrupted file") {
		t.Fatal("wrong password", code, out, errOut)
	}
	corrupt := filepath.Join(root, "corrupt.fawsec")
	if err = os.WriteFile(corrupt, append(append([]byte(nil), raw[:len(raw)-3]...), 0, 0, 0), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(avReportPasswordEnv, password)
	out, errOut = encCapture(t, func() {
		code = runDecryptReportCLI([]string{"--decrypt-report", corrupt})
	})
	if code != 3 || out != "" || !strings.Contains(errOut, "wrong password or corrupted file") {
		t.Fatal("corrupt container", code, out, errOut)
	}
	notEnv := filepath.Join(root, "not-envelope.fawsec")
	if err = os.WriteFile(notEnv, []byte("plain"), 0600); err != nil {
		t.Fatal(err)
	}
	out, errOut = encCapture(t, func() {
		code = runDecryptReportCLI([]string{"--decrypt-report", notEnv})
	})
	if code != 3 || out != "" || !strings.Contains(errOut, "not a FAWSEC1 envelope") {
		t.Fatal("not envelope", code, out, errOut)
	}

	// Invalid argument combinations keep exit code 64.
	for _, args := range [][]string{
		{"--scan-customav", archive, "--report-encrypted"},
		{"--scan-customav", archive, "--report", filepath.Join(root, "x.fawsec"), "--report-password-stdin"},
		{"--scan-customav", archive, "--report", filepath.Join(root, "x.fawsec"), "--bogus"},
		{"--scan-customav", archive, "--report"},
		{"--scan-customav"},
	} {
		var c int
		encCapture(t, func() { c = runAVCLI(args) })
		if c != 64 {
			t.Fatal("expected 64 for", args, c)
		}
	}
	for _, args := range [][]string{
		{"--decrypt-report"},
		{"--decrypt-report", encrypted, "--bogus"},
		{"--decrypt-report", encrypted, "--report-password-stdin", "--report-password-stdin"},
	} {
		var c int
		encCapture(t, func() { c = runDecryptReportCLI(args) })
		if c != 64 {
			t.Fatal("expected 64 for", args, c)
		}
	}
}

func TestEncryptedReportStdinPasswordEdgeCases(t *testing.T) {
	// A password line longer than the limit is rejected without reading forever.
	encWithStdin(t, bytes.Repeat([]byte("a"), avReportMaxPasswordLen+10), func() {
		if _, err := readAVReportPassword(true); err == nil {
			t.Fatal("oversized stdin line accepted")
		}
	})
	// EOF without newline still yields the password.
	encWithStdin(t, []byte("no newline password"), func() {
		pw, err := readAVReportPassword(true)
		if err != nil || string(pw) != "no newline password" {
			t.Fatal("EOF password", string(pw), err)
		}
		clear(pw)
	})
	// Trailing spaces are part of the password; CR/LF are not.
	encWithStdin(t, []byte("space password  \n"), func() {
		pw, err := readAVReportPassword(true)
		if err != nil || string(pw) != "space password  " {
			t.Fatal("trailing spaces trimmed", string(pw), err)
		}
		clear(pw)
	})
	// Empty stdin line is an error.
	encWithStdin(t, []byte("\n"), func() {
		if _, err := readAVReportPassword(true); err == nil {
			t.Fatal("empty stdin line accepted")
		}
	})
}
