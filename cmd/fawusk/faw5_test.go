package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIFAW5RoundtripAndDedup(t *testing.T) {
	t.Setenv(cliPasswordEnv, "")
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	payload := cliTestPayload(300 * 1024)
	cliWrite(t, filepath.Join(src, "a.bin"), payload)
	cliWrite(t, filepath.Join(src, "sub", "b.bin"), payload)
	cliWrite(t, filepath.Join(src, "hello.txt"), []byte("hello faw5"))

	out := filepath.Join(tmp, "out.faw")
	code, stdout, stderr := cliTestRun("pack", src, "-o", out, "--format", "faw5", "--level", "6", "--codec", "auto", "--skip-scan")
	if code != 0 || stderr != "" {
		t.Fatalf("pack exit=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "FAW 5:") || !strings.Contains(stdout, "dedup saved") {
		t.Fatalf("pack output missing FAW 5 stats: %q", stdout)
	}

	ctx := withFAW5Password(context.Background(), "")
	st, err := faw5ArchiveStats(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	if st.Files != 3 || st.Dirs < 1 {
		t.Fatalf("stats = %+v", st)
	}
	if st.DedupSaved == 0 || st.UniqueBytes >= st.RawBytes {
		t.Fatalf("expected real deduplication: %+v", st)
	}

	code, stdout, stderr = cliTestRun("list", out)
	if code != 0 || stderr != "" {
		t.Fatalf("list exit=%d stderr=%q", code, stderr)
	}
	for _, want := range []string{"src/", "src/a.bin", "src/sub/b.bin", "src/hello.txt"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("list missing %q:\n%s", want, stdout)
		}
	}

	code, stdout, stderr = cliTestRun("verify", out)
	if code != 0 || stderr != "" {
		t.Fatalf("verify exit=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "OK") || !strings.Contains(stdout, "FAW 5") {
		t.Fatalf("verify output = %q", stdout)
	}

	dest := filepath.Join(tmp, "unpacked")
	code, stdout, stderr = cliTestRun("unpack", out, "-d", dest)
	if code != 0 || stderr != "" {
		t.Fatalf("unpack exit=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "Extracted 3 files") {
		t.Fatalf("unpack output = %q", stdout)
	}
	if got := cliRead(t, filepath.Join(dest, "src", "a.bin")); string(got) != string(payload) {
		t.Fatalf("a.bin mismatch (%d bytes)", len(got))
	}
	if got := cliRead(t, filepath.Join(dest, "src", "sub", "b.bin")); string(got) != string(payload) {
		t.Fatalf("b.bin mismatch (%d bytes)", len(got))
	}
	if got := string(cliRead(t, filepath.Join(dest, "src", "hello.txt"))); got != "hello faw5" {
		t.Fatalf("hello.txt = %q", got)
	}

	sel := filepath.Join(tmp, "selected")
	code, _, stderr = cliTestRun("unpack", out, "-d", sel, "--selected", "src/hello.txt")
	if code != 0 || stderr != "" {
		t.Fatalf("selected unpack exit=%d stderr=%q", code, stderr)
	}
	if got := string(cliRead(t, filepath.Join(sel, "src", "hello.txt"))); got != "hello faw5" {
		t.Fatalf("selected hello.txt = %q", got)
	}
	if _, err := os.Lstat(filepath.Join(sel, "src", "a.bin")); !os.IsNotExist(err) {
		t.Fatalf("unselected file was extracted: %v", err)
	}
}

func TestCLIFAW5Encrypted(t *testing.T) {
	t.Setenv(cliPasswordEnv, "")
	tmp := t.TempDir()
	src := filepath.Join(tmp, "secret")
	pass := "faw5-test-pass"
	cliWrite(t, filepath.Join(src, "note.txt"), []byte("encrypted FAW 5 payload"))
	out := filepath.Join(tmp, "enc.faw")

	code, stdout, stderr := cliTestRun("pack", src, "-o", out, "--format", "faw5", "--password", pass, "--skip-scan")
	if code != 0 || stderr != "" {
		t.Fatalf("encrypted pack exit=%d stderr=%q", code, stderr)
	}
	if strings.Contains(stdout, pass) {
		t.Fatal("pack output leaked password")
	}
	if !faw5ArchiveNeedsPassword(out) {
		t.Fatal("faw5ArchiveNeedsPassword = false for encrypted archive")
	}

	for _, args := range [][]string{
		{"list", out},
		{"list", out, "--password", "wrong-faw5-pass"},
		{"verify", out},
		{"verify", out, "--password", "wrong-faw5-pass"},
	} {
		code, outText, errText := cliTestRun(args...)
		if code != cliExitError {
			t.Fatalf("%v exit=%d, want %d (out=%q err=%q)", args, code, cliExitError, outText, errText)
		}
		if outText != "" {
			t.Errorf("%v printed stdout on error: %q", args, outText)
		}
		if strings.Contains(outText+errText, pass) || strings.Contains(outText+errText, "wrong-faw5-pass") {
			t.Errorf("%v leaked password: %q", args, errText)
		}
	}

	badDest := filepath.Join(tmp, "bad-dest")
	if code, _, stderr := cliTestRun("unpack", out, "-d", badDest, "--password", "wrong-faw5-pass"); code != cliExitError || stderr == "" {
		t.Fatalf("unpack wrong password exit=%d stderr=%q", code, stderr)
	}
	if _, err := os.Lstat(badDest); !os.IsNotExist(err) {
		t.Fatalf("failed unpack published destination: %v", err)
	}

	code, stdout, stderr = cliTestRun("list", out, "--password", pass)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "note.txt") || strings.Contains(stdout, pass) {
		t.Fatalf("list encrypted exit=%d out=%q err=%q", code, stdout, stderr)
	}
	code, stdout, stderr = cliTestRun("verify", out, "--password", pass)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "OK") {
		t.Fatalf("verify encrypted exit=%d out=%q err=%q", code, stdout, stderr)
	}
	dest := filepath.Join(tmp, "dest")
	code, _, stderr = cliTestRun("unpack", out, "-d", dest, "--password", pass)
	if code != 0 || stderr != "" {
		t.Fatalf("unpack encrypted exit=%d stderr=%q", code, stderr)
	}
	if got := string(cliRead(t, filepath.Join(dest, "secret", "note.txt"))); got != "encrypted FAW 5 payload" {
		t.Fatalf("decrypted payload = %q", got)
	}

	t.Setenv(cliPasswordEnv, pass)
	if code, _, stderr := cliTestRun("list", out); code != 0 || stderr != "" {
		t.Fatalf("list via env password exit=%d stderr=%q", code, stderr)
	}
}

func TestCLIFAW5CorruptArchive(t *testing.T) {
	t.Setenv(cliPasswordEnv, "")
	tmp := t.TempDir()
	src := filepath.Join(tmp, "data")
	cliWrite(t, filepath.Join(src, "big.bin"), cliTestPayload(200*1024))
	out := filepath.Join(tmp, "good.faw")
	if code, _, stderr := cliTestRun("pack", src, "-o", out, "--format", "faw5", "--skip-scan"); code != 0 || stderr != "" {
		t.Fatalf("pack exit=%d stderr=%q", code, stderr)
	}
	corrupt := filepath.Join(tmp, "corrupt.faw")
	if err := os.WriteFile(corrupt, cliRead(t, out), 0600); err != nil {
		t.Fatal(err)
	}
	data := cliRead(t, corrupt)
	if len(data) < 100 {
		t.Fatalf("archive too small: %d", len(data))
	}
	cliFlipByte(t, corrupt, 70)

	code, stdout, stderr := cliTestRun("verify", corrupt)
	if code != cliExitError || stderr == "" {
		t.Fatalf("verify corrupt exit=%d out=%q err=%q", code, stdout, stderr)
	}
	dest := filepath.Join(tmp, "corrupt-dest")
	code, _, stderr = cliTestRun("unpack", corrupt, "-d", dest)
	if code != cliExitError || stderr == "" {
		t.Fatalf("unpack corrupt exit=%d stderr=%q", code, stderr)
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		t.Fatalf("corrupt archive published destination: %v", err)
	}

	// A truncated archive must be rejected as well.
	trunc := filepath.Join(tmp, "trunc.faw")
	if err := os.WriteFile(trunc, data[:len(data)-16], 0600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := cliTestRun("verify", trunc); code != cliExitError || stderr == "" {
		t.Fatalf("verify truncated exit=%d stderr=%q", code, stderr)
	}
}

func TestCLIFAW5CustomAVScan(t *testing.T) {
	t.Setenv(cliPasswordEnv, "")
	tmp := t.TempDir()
	src := filepath.Join(tmp, "docs")
	cliWrite(t, filepath.Join(src, "notes.txt"), []byte("fawusk beta 3 faw5 clean text file\n"))
	cliWrite(t, filepath.Join(src, "sub", "readme.md"), []byte("# clean\n"))
	out := filepath.Join(tmp, "scanned.faw")
	code, stdout, stderr := cliTestRun("pack", src, "-o", out, "--format", "faw5")
	if code != 0 || stderr != "" {
		t.Fatalf("scanned pack exit=%d out=%q err=%q", code, stdout, stderr)
	}
	ctx := context.Background()
	res := scanSecurity(ctx, out, nil)
	if !res.permitted() || res.FormatVersion != 5 {
		t.Fatalf("FAW5 scan result = %+v", res)
	}
	if _, err := NewFawReader(out); err != nil {
		t.Fatalf("NewFawReader(FAW5): %v", err)
	}
	dest := filepath.Join(tmp, "unpacked")
	code, stdout, stderr = cliTestRun("unpack", out, "-d", dest)
	if code != 0 || stderr != "" {
		t.Fatalf("scanned unpack exit=%d out=%q err=%q", code, stdout, stderr)
	}
	if got := string(cliRead(t, filepath.Join(dest, "docs", "notes.txt"))); got != "fawusk beta 3 faw5 clean text file\n" {
		t.Fatalf("notes.txt = %q", got)
	}
}

func TestFAW5UsageValidation(t *testing.T) {
	t.Setenv(cliPasswordEnv, "")
	tmp := t.TempDir()
	src := filepath.Join(tmp, "in.txt")
	cliWrite(t, src, []byte("x"))
	out := filepath.Join(tmp, "out.faw")
	for _, args := range [][]string{
		{"pack", src, "-o", filepath.Join(tmp, "out.zip"), "--format", "faw5"},
		{"pack", src, "-o", out, "--format", "faw5", "--codec", "lzma2"},
		{"pack", src, "-o", out, "--format", "faw5", "--recovery", "-1"},
		{"pack", src, "-o", out, "--format", "faw5", "--recovery", "6"},
		{"pack", src, "-o", out, "--format", "faw5", "--volume-mb", "-1"},
		{"pack", src, "-o", out, "--format", "faw5", "--volume-mb", "1048577"},
	} {
		code, stdout, stderr := cliTestRun(args...)
		if code != cliExitUsage || stdout != "" || stderr == "" {
			t.Fatalf("%v exit=%d out=%q err=%q", args, code, stdout, stderr)
		}
	}
}

func TestUIFAW5PackRecoveryAndVolumes(t *testing.T) {
	s, ts := uiTestServer(t)
	work := t.TempDir()
	src := filepath.Join(work, "src")
	payload := cliTestPayload(1_300_000)
	cliWrite(t, filepath.Join(src, "big.bin"), payload)
	out := filepath.Join(work, "ui-vol.faw")
	code, raw := uiCall(t, s, ts, "POST", "/api/pack", map[string]any{
		"paths": []string{src}, "format": "faw5", "level": 1, "output": out,
		"recovery": 2, "volume_mb": 1, "skip_scan": true,
	})
	if code != 200 || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("pack: status=%d body=%s", code, raw)
	}
	if _, err := os.Stat(out + ".001"); err != nil {
		t.Fatalf("first volume missing: %v", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("single-file output unexpectedly exists: %v", err)
	}
	code, raw = uiCall(t, s, ts, "POST", "/api/open", map[string]any{"path": out + ".001"})
	if code != 200 || !strings.Contains(string(raw), "big.bin") {
		t.Fatalf("open volume: status=%d body=%s", code, raw)
	}
	dest := filepath.Join(work, "dest")
	code, raw = uiCall(t, s, ts, "POST", "/api/unpack", map[string]any{"path": out + ".001", "dest": dest})
	if code != 200 || !strings.Contains(string(raw), `"ok":true`) {
		t.Fatalf("unpack volume: status=%d body=%s", code, raw)
	}
	if got := cliRead(t, filepath.Join(dest, "src", "big.bin")); string(got) != string(payload) {
		t.Fatalf("unpacked volume content mismatch: %d bytes", len(got))
	}
}
