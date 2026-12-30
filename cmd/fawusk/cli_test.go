package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"engine/v2"
)

func cliTestRun(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := runCLI(args, &out, &errb)
	return code, out.String(), errb.String()
}

func cliWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func cliRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func cliTestPayload(n int) []byte {
	b := make([]byte, n)
	var x uint32 = 0x12345678
	for i := range b {
		x = x*1664525 + 1013904223
		b[i] = byte(x >> 24)
	}
	return b
}

func cliFlipByte(t *testing.T, path string, off int) {
	t.Helper()
	b := cliRead(t, path)
	if off < 0 || off >= len(b) {
		t.Fatalf("offset %d outside %s (%d bytes)", off, path, len(b))
	}
	b[off] ^= 0x5A
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCLIInvocationDetection(t *testing.T) {
	for _, a := range [][]string{
		{"pack", "x"}, {"unpack", "a.faw"}, {"list", "a.faw"}, {"verify", "a.faw"},
		{"repair", "a.faw"}, {"help"}, {"version"}, {"--help"}, {"-h"}, {"--version"},
	} {
		if !cliInvoked(a) {
			t.Errorf("cliInvoked(%v) = false, want true", a)
		}
	}
	for _, a := range [][]string{
		nil, {}, {"--no-browser"}, {"--port", "8080"}, {"--scan-customav", "a.faw"},
		{"--decrypt-report", "r.fawsec"}, {"--cleanup-preview"}, {"a.faw"}, {"file.txt"},
	} {
		if cliInvoked(a) {
			t.Errorf("cliInvoked(%v) = true, want false", a)
		}
	}
}

func TestCLIHelpAndVersion(t *testing.T) {
	code, out, errb := cliTestRun("--version")
	if code != 0 || errb != "" {
		t.Fatalf("--version code=%d stderr=%q", code, errb)
	}
	if !strings.Contains(out, appVersion) || !strings.Contains(out, engine.Version) {
		t.Fatalf("--version output missing versions: %q", out)
	}
	code, out2, _ := cliTestRun("version")
	if code != 0 || out2 != out {
		t.Fatalf("version mismatch: %d %q vs %q", code, out2, out)
	}
	if code, _, _ := cliTestRun("--version", "extra"); code != cliExitUsage {
		t.Fatalf("version extra arg exit=%d, want %d", code, cliExitUsage)
	}

	for _, args := range [][]string{
		{"--help"}, {"-h"}, {"help"}, {"help", "pack"}, {"pack", "--help"}, {"pack", "-h"},
		{"unpack", "--help"}, {"list", "--help"}, {"verify", "--help"}, {"repair", "--help"},
	} {
		code, out, errb := cliTestRun(args...)
		if code != 0 {
			t.Fatalf("%v exit=%d stderr=%q", args, code, errb)
		}
		if !strings.Contains(out, "Usage:") && !strings.Contains(out, "Commands:") {
			t.Fatalf("%v printed no usage: %q", args, out)
		}
	}

	checks := []struct {
		args []string
		want []string
	}{
		{[]string{"pack", "--help"}, []string{"--level", "--codec", "--password", "--recovery", "--volume-mb", "--format", "--skip-scan", "--quiet", "FAWUSK_PASSWORD"}},
		{[]string{"unpack", "--help"}, []string{"--dest", "--selected", "--password", "--yes", "FAWUSK_PASSWORD"}},
		{[]string{"list", "--help"}, []string{"--password", "FAWUSK_PASSWORD"}},
		{[]string{"verify", "--help"}, []string{"--password", "integrity"}},
		{[]string{"repair", "--help"}, []string{"FAW 4", "recovery"}},
	}
	for _, c := range checks {
		_, out, _ := cliTestRun(c.args...)
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%v help missing %q", c.args, w)
			}
		}
	}

	if code, _, _ := cliTestRun("help", "nope"); code != cliExitUsage {
		t.Fatalf("help unknown exit=%d, want %d", code, cliExitUsage)
	}
	if code, _, _ := cliTestRun("frobnicate"); code != cliExitUsage {
		t.Fatalf("unknown command exit=%d, want %d", code, cliExitUsage)
	}
	if code, _, _ := cliTestRun(); code != cliExitUsage {
		t.Fatalf("no args exit=%d, want %d", code, cliExitUsage)
	}
}

func TestCLIFlagParsing(t *testing.T) {
	specs := []cliFlag{
		{name: "output", short: "o", hasValue: true},
		{name: "level", hasValue: true},
		{name: "quiet", short: "q"},
		{name: "selected", hasValue: true, repeat: true},
	}
	p, err := parseCLIFlags([]string{"-o", "out.faw", "--level=9", "--quiet", "a", "--selected", "x", "--selected=y", "--", "-z"}, specs)
	if err != nil {
		t.Fatal(err)
	}
	if p.value("output") != "out.faw" || p.value("level") != "9" || !p.bools["quiet"] {
		t.Fatalf("unexpected parse result: %+v", p)
	}
	if got := p.values["selected"]; len(got) != 2 || got[0] != "x" || got[1] != "y" {
		t.Fatalf("repeatable values = %v", got)
	}
	if len(p.pos) != 2 || p.pos[0] != "a" || p.pos[1] != "-z" {
		t.Fatalf("positional = %v", p.pos)
	}
	if p2, err := parseCLIFlags([]string{"-o=eq.faw", "-h"}, specs); err != nil || p2.value("output") != "eq.faw" || !p2.bools["help"] {
		t.Fatalf("short =value / -h failed: %+v %v", p2, err)
	}
	for _, bad := range [][]string{
		{"--unknown"}, {"-x"}, {"--level"}, {"-o"}, {"--quiet=1"}, {"-o", "a", "-o", "b"},
		{"--help=1"},
	} {
		if _, err := parseCLIFlags(bad, specs); err == nil {
			t.Errorf("parseCLIFlags(%v) succeeded, want error", bad)
		}
	}
}

func TestCLIUsageValidation(t *testing.T) {
	t.Setenv(cliPasswordEnv, "")
	usageCases := [][]string{
		{"pack"},
		{"pack", "input"},
		{"pack", "input", "-o"},
		{"pack", "input", "-o", ""},
		{"pack", "input", "-o", "out.faw", "--level", "5"},
		{"pack", "input", "-o", "out.faw", "--level", "x"},
		{"pack", "input", "-o", "out.faw", "--codec", "brotli"},
		{"pack", "input", "-o", "out.faw", "--recovery", "6"},
		{"pack", "input", "-o", "out.faw", "--recovery", "-1"},
		{"pack", "input", "-o", "out.faw", "--volume-mb", "-1"},
		{"pack", "input", "-o", "out.faw", "--format", "tar"},
		{"pack", "input", "-o", "out.faw", "--format", "zip", "--password", "x"},
		{"pack", "input", "-o", "out.faw", "--format", "faw3", "--password", "x"},
		{"pack", "input", "-o", "out.faw", "--format", "faw3", "--codec", "zstd"},
		{"pack", "input", "-o", "out.faw", "--format", "faw2", "--recovery", "2"},
		{"pack", "input", "-o", "out.faw", "--format", "faw1", "--volume-mb", "1"},
		{"pack", "input", "-o", "out.zip"},
		{"pack", "input", "-o", "out.faw", "--password="},
		{"pack", "input", "-o", "out.faw", "--bogus"},
		{"unpack"},
		{"unpack", "a", "b"},
		{"unpack", "a", "--selected", ""},
		{"unpack", "a", "-d", ""},
		{"list"},
		{"list", "a", "b"},
		{"verify"},
		{"verify", "a", "b"},
		{"repair"},
		{"repair", "a", "b"},
		{"repair", "--password=", "a"},
	}
	for _, args := range usageCases {
		code, _, errb := cliTestRun(args...)
		if code != cliExitUsage {
			t.Errorf("%v exit=%d, want %d (stderr=%q)", args, code, cliExitUsage, errb)
		}
		if errb == "" {
			t.Errorf("%v printed no usage error", args)
		}
	}
	// Valid syntax with a missing input is an operation error (1), not usage (2).
	code, _, errb := cliTestRun("pack", "input", "-o", "out.faw")
	if code != cliExitError || errb == "" {
		t.Fatalf("pack missing input exit=%d stderr=%q, want %d", code, errb, cliExitError)
	}
}

func TestCLIRoundtrip(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(cliPasswordEnv, "")
	const pass = "cli-secret-1"

	src := filepath.Join(tmp, "src")
	hello := []byte("hello fawusk cli\n")
	payload := cliTestPayload(4000)
	cliWrite(t, filepath.Join(src, "hello.txt"), hello)
	cliWrite(t, filepath.Join(src, "sub", "data.bin"), payload)
	cliWrite(t, filepath.Join(src, "empty.txt"), []byte{})

	// ---- pack: password + recovery + volume split ----
	base := filepath.Join(tmp, "bundle.faw")
	code, out, errb := cliTestRun("pack", "--level=1", "--codec", "zstd", "--password", pass, "--recovery", "2", "--volume-mb", "1", "-o", base, src)
	if code != 0 {
		t.Fatalf("pack exit=%d stderr=%q", code, errb)
	}
	if !strings.Contains(out, "Created") {
		t.Fatalf("pack output = %q", out)
	}
	if strings.Contains(out, pass) || strings.Contains(errb, pass) {
		t.Fatal("pack leaked the password")
	}
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Fatalf("volume pack must use .001 volume, base exists: %v", err)
	}
	if _, err := os.Stat(base + ".001"); err != nil {
		t.Fatalf("volume %s.001 missing: %v", base, err)
	}
	vol := base + ".001"

	// Password errors are clean, non-zero and never echo the password.
	for _, args := range [][]string{
		{"list", vol},
		{"list", vol, "--password", "wrong-secret-xyz"},
		{"verify", vol},
		{"verify", vol, "--password", "wrong-secret-xyz"},
	} {
		code, out, errb := cliTestRun(args...)
		if code != cliExitError {
			t.Fatalf("%v exit=%d, want %d (out=%q err=%q)", args, code, cliExitError, out, errb)
		}
		if out != "" {
			t.Errorf("%v printed stdout on error: %q", args, out)
		}
		if strings.Contains(out+errb, pass) || strings.Contains(out+errb, "wrong-secret-xyz") {
			t.Errorf("%v leaked a password: %q", args, errb)
		}
		if !strings.Contains(errb, "password") {
			t.Errorf("%v stderr lacks password message: %q", args, errb)
		}
	}

	// ---- list ----
	code, out, errb = cliTestRun("list", vol, "--password", pass)
	if code != 0 || errb != "" {
		t.Fatalf("list exit=%d stderr=%q", code, errb)
	}
	for _, want := range []string{"src/", "src/hello.txt", "src/sub/data.bin", "src/empty.txt"} {
		if !strings.Contains(out, want) {
			t.Errorf("list output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, pass) {
		t.Fatal("list leaked the password")
	}
	// The logical base path resolves to the volume set too.
	if code, out2, errb := cliTestRun("list", base, "--password", pass); code != 0 || out2 != out {
		t.Fatalf("list via base path exit=%d stderr=%q", code, errb)
	}

	// ---- env password and flag precedence ----
	t.Setenv(cliPasswordEnv, pass)
	if code, _, errb := cliTestRun("list", vol); code != 0 {
		t.Fatalf("list via FAWUSK_PASSWORD exit=%d stderr=%q", code, errb)
	}
	t.Setenv(cliPasswordEnv, "bad-env-password")
	if code, _, _ := cliTestRun("list", vol); code != cliExitError {
		t.Fatalf("list with wrong env password exit=%d, want %d", code, cliExitError)
	}
	if code, _, errb := cliTestRun("list", vol, "--password", pass); code != 0 {
		t.Fatalf("flag must override env password: exit=%d stderr=%q", code, errb)
	}
	t.Setenv(cliPasswordEnv, "")

	// ---- pack using env password ----
	envArchive := filepath.Join(tmp, "envpass.faw")
	t.Setenv(cliPasswordEnv, "env-pass-9")
	if code, _, errb := cliTestRun("pack", "--level", "1", "--skip-scan", "-o", envArchive, src); code != 0 {
		t.Fatalf("pack with env password exit=%d stderr=%q", code, errb)
	}
	if code, _, errb := cliTestRun("list", envArchive); code != 0 {
		t.Fatalf("list env-password archive exit=%d stderr=%q", code, errb)
	}
	if code, _, _ := cliTestRun("list", envArchive, "--password", "not-the-env-pass"); code != cliExitError {
		t.Fatalf("flag must override env on encrypted archive, exit=%d", code)
	}
	t.Setenv(cliPasswordEnv, "")

	// ---- verify ----
	code, out, errb = cliTestRun("verify", vol, "--password", pass)
	if code != 0 || errb != "" {
		t.Fatalf("verify exit=%d stderr=%q", code, errb)
	}
	if !strings.Contains(out, "OK") || !strings.Contains(out, "FAW 4") {
		t.Fatalf("verify output = %q", out)
	}

	// ---- unpack: wrong password, then explicit dest ----
	badDest := filepath.Join(tmp, "bad-dest")
	if code, _, errb := cliTestRun("unpack", vol, "-d", badDest, "--password", "wrong-secret-xyz"); code != cliExitError || errb == "" {
		t.Fatalf("unpack wrong password exit=%d stderr=%q", code, errb)
	}
	if _, err := os.Stat(badDest); !os.IsNotExist(err) {
		t.Fatalf("failed unpack published destination: %v", err)
	}
	dest := filepath.Join(tmp, "out")
	code, out, errb = cliTestRun("unpack", vol, "-d", dest, "--password", pass)
	if code != 0 || errb != "" {
		t.Fatalf("unpack exit=%d stderr=%q", code, errb)
	}
	if !strings.Contains(out, "Extracted") {
		t.Fatalf("unpack output = %q", out)
	}
	if got := cliRead(t, filepath.Join(dest, "src", "hello.txt")); !bytes.Equal(got, hello) {
		t.Fatalf("hello.txt content mismatch: %q", got)
	}
	if got := cliRead(t, filepath.Join(dest, "src", "sub", "data.bin")); !bytes.Equal(got, payload) {
		t.Fatal("data.bin content mismatch")
	}
	if got := cliRead(t, filepath.Join(dest, "src", "empty.txt")); len(got) != 0 {
		t.Fatalf("empty.txt size = %d", len(got))
	}
	// Existing destination is refused.
	if code, _, _ := cliTestRun("unpack", vol, "-d", dest, "--password", pass); code != cliExitError {
		t.Fatalf("unpack into existing dest exit=%d, want %d", code, cliExitError)
	}

	// ---- unpack: default destination = base name without extension in cwd ----
	cwd := filepath.Join(tmp, "cwd")
	if err := os.MkdirAll(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
	code, out, errb = cliTestRun("unpack", vol, "--password", pass, "--quiet")
	if code != 0 || errb != "" {
		t.Fatalf("unpack default dest exit=%d stderr=%q", code, errb)
	}
	if out != "" {
		t.Fatalf("--quiet printed %q", out)
	}
	if got := cliRead(t, filepath.Join(cwd, "bundle", "src", "hello.txt")); !bytes.Equal(got, hello) {
		t.Fatalf("default-dest file mismatch: %q", got)
	}

	// ---- unpack: --selected ----
	selDest := filepath.Join(tmp, "selected")
	code, _, errb = cliTestRun("unpack", vol, "-d", selDest, "--password", pass, "--selected", "src/hello.txt")
	if code != 0 {
		t.Fatalf("unpack --selected exit=%d stderr=%q", code, errb)
	}
	if got := cliRead(t, filepath.Join(selDest, "src", "hello.txt")); !bytes.Equal(got, hello) {
		t.Fatal("selected file mismatch")
	}
	if _, err := os.Stat(filepath.Join(selDest, "src", "sub", "data.bin")); !os.IsNotExist(err) {
		t.Fatalf("unselected file was extracted: %v", err)
	}
	if code, _, errb := cliTestRun("unpack", vol, "-d", filepath.Join(tmp, "selmissing"), "--password", pass, "--selected", "src/nope.txt"); code != cliExitError || !strings.Contains(errb, "not found") {
		t.Fatalf("unpack missing entry exit=%d stderr=%q", code, errb)
	}

	// ---- pack: extension append and --quiet ----
	noExt := filepath.Join(tmp, "noext")
	code, out, errb = cliTestRun("pack", "--level", "1", "--skip-scan", "-o", noExt, src)
	if code != 0 || errb != "" {
		t.Fatalf("pack no-ext exit=%d stderr=%q", code, errb)
	}
	if !strings.Contains(out, "Created") || !strings.Contains(out, noExt+".faw") {
		t.Fatalf("pack no-ext output = %q", out)
	}
	if _, err := os.Stat(noExt + ".faw"); err != nil {
		t.Fatalf("pack did not append .faw: %v", err)
	}
	quietOut := filepath.Join(tmp, "quiet.faw")
	code, out, errb = cliTestRun("pack", "--level", "1", "--skip-scan", "--quiet", "-o", quietOut, src)
	if code != 0 || errb != "" || out != "" {
		t.Fatalf("pack --quiet exit=%d out=%q err=%q", code, out, errb)
	}
	if _, err := os.Stat(quietOut); err != nil {
		t.Fatal(err)
	}

	// ---- ZIP format: pack, list, verify, unpack ----
	zipPath := filepath.Join(tmp, "z.zip")
	if code, _, errb := cliTestRun("pack", "--format", "zip", "--level", "1", "--skip-scan", "-o", zipPath, src); code != 0 {
		t.Fatalf("pack zip exit=%d stderr=%q", code, errb)
	}
	code, out, errb = cliTestRun("list", zipPath)
	if code != 0 || errb != "" || !strings.Contains(out, "src/hello.txt") {
		t.Fatalf("list zip exit=%d out=%q err=%q", code, out, errb)
	}
	code, out, errb = cliTestRun("verify", zipPath)
	if code != 0 || errb != "" || !strings.Contains(out, "OK") || !strings.Contains(out, "ZIP") {
		t.Fatalf("verify zip exit=%d out=%q err=%q", code, out, errb)
	}
	zipDest := filepath.Join(tmp, "zip-out")
	if code, _, errb := cliTestRun("unpack", zipPath, "-d", zipDest); code != 0 {
		t.Fatalf("unpack zip exit=%d stderr=%q", code, errb)
	}
	if got := cliRead(t, filepath.Join(zipDest, "src", "sub", "data.bin")); !bytes.Equal(got, payload) {
		t.Fatal("zip extract content mismatch")
	}
}

func TestCLIScanPolicyAndConsent(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(cliPasswordEnv, "")
	src := filepath.Join(tmp, "bad")
	eicar := avEICAR(t)
	cliWrite(t, filepath.Join(src, "eicar.txt"), eicar)
	outPath := filepath.Join(tmp, "bad.faw")

	// Default pack scans and refuses a blocked archive.
	code, _, errb := cliTestRun("pack", "--level", "1", "-o", outPath, src)
	if code != cliExitError {
		t.Fatalf("pack with EICAR exit=%d, want %d (stderr=%q)", code, cliExitError, errb)
	}
	if !strings.Contains(errb, "CustomAV") {
		t.Fatalf("pack with EICAR stderr = %q", errb)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("blocked archive was published: %v", err)
	}
	// --skip-scan packs at the caller's own risk.
	if code, _, errb := cliTestRun("pack", "--level", "1", "--skip-scan", "-o", outPath, src); code != 0 {
		t.Fatalf("pack --skip-scan exit=%d stderr=%q", code, errb)
	}
	// Unpack without --yes is refused by CustomAV and nothing is published.
	destNo := filepath.Join(tmp, "dest-no")
	if code, _, errb := cliTestRun("unpack", outPath, "-d", destNo); code != cliExitError || errb == "" {
		t.Fatalf("unpack blocked exit=%d stderr=%q", code, errb)
	}
	if _, err := os.Stat(destNo); !os.IsNotExist(err) {
		t.Fatalf("blocked unpack published files: %v", err)
	}
	// --yes grants risk consent after the full scan, like the GUI.
	destYes := filepath.Join(tmp, "dest-yes")
	code, out, errb := cliTestRun("unpack", outPath, "-d", destYes, "--yes")
	if code != 0 {
		t.Fatalf("unpack --yes exit=%d stderr=%q", code, errb)
	}
	if !strings.Contains(out, "Extracted") {
		t.Fatalf("unpack --yes output = %q", out)
	}
	if got := cliRead(t, filepath.Join(destYes, "bad", "eicar.txt")); !bytes.Equal(got, eicar) {
		t.Fatal("--yes extracted content mismatch")
	}
}

func TestCLIVerifyCorruptionAndRepair(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(cliPasswordEnv, "")
	src := filepath.Join(tmp, "src")
	payload := cliTestPayload(300 << 10)
	cliWrite(t, filepath.Join(src, "payload.bin"), payload)

	// ---- FAW 4 without recovery: verify passes, corruption fails ----
	plain := filepath.Join(tmp, "plain.faw")
	if code, _, errb := cliTestRun("pack", "--level", "1", "--skip-scan", "-o", plain, src); code != 0 {
		t.Fatalf("pack plain exit=%d stderr=%q", code, errb)
	}
	code, out, errb := cliTestRun("verify", plain)
	if code != 0 || errb != "" || !strings.Contains(out, "OK") || !strings.Contains(out, "FAW 4") {
		t.Fatalf("verify plain exit=%d out=%q err=%q", code, out, errb)
	}
	cliFlipByte(t, plain, 300)
	if code, _, errb := cliTestRun("verify", plain); code != cliExitError || !strings.Contains(errb, "verify failed") {
		t.Fatalf("verify corrupted exit=%d stderr=%q", code, errb)
	}
	if code, _, errb := cliTestRun("repair", plain); code != cliExitError || !strings.Contains(errb, "no recovery") {
		t.Fatalf("repair without recovery exit=%d stderr=%q", code, errb)
	}

	// ---- FAW 4 with recovery + password: repair restores the archive ----
	const repairPass = "repair-secret"
	rec := filepath.Join(tmp, "recovery.faw")
	if code, _, errb := cliTestRun("pack", "--level", "1", "--recovery", "5", "--password", repairPass, "--skip-scan", "-o", rec, src); code != 0 {
		t.Fatalf("pack recovery exit=%d stderr=%q", code, errb)
	}
	if code, _, errb := cliTestRun("verify", rec, "--password", repairPass); code != 0 {
		t.Fatalf("verify intact recovery archive exit=%d stderr=%q", code, errb)
	}
	cliFlipByte(t, rec, 300)
	code, out, errb = cliTestRun("repair", rec, "--password", repairPass)
	if code != 0 || errb != "" {
		t.Fatalf("repair exit=%d stderr=%q", code, errb)
	}
	if !strings.Contains(out, "Repaired") {
		t.Fatalf("repair output = %q", out)
	}
	code, out, errb = cliTestRun("verify", rec, "--password", repairPass)
	if code != 0 || errb != "" || !strings.Contains(out, "OK") {
		t.Fatalf("verify after repair exit=%d out=%q err=%q", code, out, errb)
	}
	restored := filepath.Join(tmp, "restored")
	if code, _, errb := cliTestRun("unpack", rec, "-d", restored, "--password", repairPass); code != 0 {
		t.Fatalf("unpack after repair exit=%d stderr=%q", code, errb)
	}
	if got := cliRead(t, filepath.Join(restored, "src", "payload.bin")); !bytes.Equal(got, payload) {
		t.Fatal("payload after repair mismatch")
	}
	// A second repair reports the archive as intact.
	code, out, errb = cliTestRun("repair", rec)
	if code != 0 || errb != "" || !strings.Contains(out, "intact") {
		t.Fatalf("second repair exit=%d out=%q err=%q", code, out, errb)
	}

	// ---- repair rejects non-FAW 4 ----
	zipPath := filepath.Join(tmp, "z.zip")
	if code, _, errb := cliTestRun("pack", "--format", "zip", "--level", "1", "--skip-scan", "-o", zipPath, src); code != 0 {
		t.Fatalf("pack zip exit=%d stderr=%q", code, errb)
	}
	if code, _, errb := cliTestRun("repair", zipPath); code != cliExitError || !strings.Contains(errb, "only for FAW 4") {
		t.Fatalf("repair zip exit=%d stderr=%q", code, errb)
	}
	// Corrupting the compressed data of the first ZIP entry fails verify.
	zb := cliRead(t, zipPath)
	if len(zb) < 30 || string(zb[:4]) != "PK\x03\x04" {
		t.Fatal("zip local header missing")
	}
	off := 30 + int(binary.LittleEndian.Uint16(zb[26:28])) + int(binary.LittleEndian.Uint16(zb[28:30])) + 1
	if off >= len(zb)-22 {
		t.Fatalf("unexpected zip layout: data offset %d, size %d", off, len(zb))
	}
	zb[off] ^= 0xFF
	if err := os.WriteFile(zipPath, zb, 0600); err != nil {
		t.Fatal(err)
	}
	if code, _, errb := cliTestRun("verify", zipPath); code != cliExitError || !strings.Contains(errb, "verify failed") {
		t.Fatalf("verify corrupted zip exit=%d stderr=%q", code, errb)
	}
}

func TestCLILegacyFormats(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv(cliPasswordEnv, "")
	src := filepath.Join(tmp, "src")
	data := []byte("legacy format payload\n")
	cliWrite(t, filepath.Join(src, "a.txt"), data)
	for _, format := range []string{"faw1", "faw2", "faw3"} {
		outPath := filepath.Join(tmp, format+".faw")
		if code, _, errb := cliTestRun("pack", "--format", format, "--level", "1", "--skip-scan", "-o", outPath, src); code != 0 {
			t.Fatalf("pack %s exit=%d stderr=%q", format, code, errb)
		}
		code, out, errb := cliTestRun("list", outPath)
		if code != 0 || errb != "" || !strings.Contains(out, "src/a.txt") {
			t.Fatalf("list %s exit=%d out=%q err=%q", format, code, out, errb)
		}
		code, out, errb = cliTestRun("verify", outPath)
		if code != 0 || errb != "" || !strings.Contains(out, "OK") {
			t.Fatalf("verify %s exit=%d out=%q err=%q", format, code, out, errb)
		}
		dest := filepath.Join(tmp, "out-"+format)
		if code, _, errb := cliTestRun("unpack", outPath, "-d", dest); code != 0 {
			t.Fatalf("unpack %s exit=%d stderr=%q", format, code, errb)
		}
		if got := cliRead(t, filepath.Join(dest, "src", "a.txt")); !bytes.Equal(got, data) {
			t.Fatalf("%s content mismatch", format)
		}
	}
}
