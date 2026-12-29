package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIFAW5UpdateLifecycle(t *testing.T) {
	dir := t.TempDir()
	client := filepath.Join(dir, "client")
	server := filepath.Join(dir, "server")
	extra := filepath.Join(dir, "extra")
	added := filepath.Join(dir, "added")
	base := strings.Repeat("alpha-block-", 18000)
	cliWrite(t, client, []byte(base+"client"))
	cliWrite(t, server, []byte(base+"server"))
	cliWrite(t, extra, []byte("to delete"))
	cliWrite(t, added, []byte(base+"added"))

	archive := filepath.Join(dir, "edit.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--skip-scan", "-o", archive, client, server, extra); code != cliExitOK {
		t.Fatalf("pack failed: %d %s", code, errOut)
	}
	code, out, errOut := cliTestRun("update", archive,
		"--add", "docs/added.txt="+added,
		"--replace", "client="+client,
		"--rename", "server=renamed-server.txt",
		"--delete", "extra")
	if code != cliExitOK {
		t.Fatalf("update failed: %d %s", code, errOut)
	}
	if !strings.Contains(out, "Updated:") || !strings.Contains(out, "Chunks: reused") {
		t.Fatalf("update output missing stats: %s", out)
	}
	code, listOut, errOut := cliTestRun("list", archive)
	if code != cliExitOK {
		t.Fatalf("list failed: %s", errOut)
	}
	if !strings.Contains(listOut, "docs/added.txt") || !strings.Contains(listOut, "renamed-server.txt") || strings.Contains(listOut, "extra") || strings.Contains(listOut, " server") {
		t.Fatalf("unexpected list after update:\n%s", listOut)
	}
	if code, _, errOut := cliTestRun("verify", archive); code != cliExitOK {
		t.Fatalf("verify after update failed: %s", errOut)
	}
	unpacked := filepath.Join(dir, "unpacked")
	if code, _, errOut := cliTestRun("unpack", "-d", unpacked, archive); code != cliExitOK {
		t.Fatalf("unpack after update failed: %s", errOut)
	}
	if got := string(cliRead(t, filepath.Join(unpacked, "docs", "added.txt"))); !strings.HasSuffix(got, "added") {
		t.Fatalf("added content mismatch")
	}
	if got := string(cliRead(t, filepath.Join(unpacked, "renamed-server.txt"))); !strings.HasSuffix(got, "server") {
		t.Fatalf("renamed content mismatch")
	}
	// Encrypted archives keep dedup working and need the password for update.
	enc := filepath.Join(dir, "enc.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--password", "secret", "--skip-scan", "-o", enc, client, server); code != cliExitOK {
		t.Fatalf("encrypted pack failed: %s", errOut)
	}
	if code, _, _ := cliTestRun("update", enc, "--password", "wrong", "--delete", "client"); code == cliExitOK {
		t.Fatalf("update with wrong password unexpectedly succeeded")
	}
	if code, _, errOut := cliTestRun("update", enc, "--password", "secret", "--rename", "server=renamed.txt"); code != cliExitOK {
		t.Fatalf("encrypted update failed: %s", errOut)
	}
	if code, _, _ := cliTestRun("verify", enc); code == cliExitOK {
		t.Fatalf("encrypted archive verify without password unexpectedly succeeded")
	}
	if code, _, errOut := cliTestRun("verify", enc, "--password", "secret"); code != cliExitOK {
		t.Fatalf("encrypted verify failed: %s", errOut)
	}
	// A failed update must not replace the original archive.
	before := cliRead(t, enc)
	if code, _, _ := cliTestRun("update", enc, "--password", "secret", "--delete", "does-not-exist.txt"); code == cliExitOK {
		t.Fatalf("deleting a missing entry unexpectedly succeeded")
	}
	if !bytes.Equal(before, cliRead(t, enc)) {
		t.Fatalf("failed update modified the archive")
	}
}

func TestCLIConvertMatrix(t *testing.T) {
	dir := t.TempDir()
	srcDir := filepath.Join(dir, "source")
	cliWrite(t, filepath.Join(srcDir, "one.txt"), []byte(strings.Repeat("convert-one-", 4000)))
	cliWrite(t, filepath.Join(srcDir, "sub", "two.bin"), []byte(strings.Repeat("convert-two-", 2000)))
	base := filepath.Join(dir, "bundle")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--skip-scan", "-o", base+".faw", srcDir); code != cliExitOK {
		t.Fatalf("pack faw5 failed: %s", errOut)
	}
	if code, _, errOut := cliTestRun("pack", "--format", "faw4", "--skip-scan", "-o", base+"-f4.faw", srcDir); code != cliExitOK {
		t.Fatalf("pack faw4 failed: %s", errOut)
	}
	if code, _, errOut := cliTestRun("pack", "--format", "zip", "--skip-scan", "-o", base+".zip", srcDir); code != cliExitOK {
		t.Fatalf("pack zip failed: %s", errOut)
	}
	mustConvert := func(args ...string) {
		t.Helper()
		if code, out, errOut := cliTestRun(append([]string{"convert"}, args...)...); code != cliExitOK {
			t.Fatalf("convert %v failed: %d %s %s", args, code, out, errOut)
		}
	}
	f5 := filepath.Join(dir, "out.faw5")
	mustConvert("--to", "faw5", base+".zip", f5)
	if code, _, errOut := cliTestRun("verify", f5); code != cliExitOK {
		t.Fatalf("verify converted faw5 failed: %s", errOut)
	}
	zipFromF5 := filepath.Join(dir, "out.zip")
	mustConvert(base+".faw", zipFromF5)
	mustConvert(zipFromF5, base+"-round.faw")
	f4 := filepath.Join(dir, "out4.faw")
	mustConvert("--to", "faw4", base+".faw", f4)
	if code, _, errOut := cliTestRun("verify", f4); code != cliExitOK {
		t.Fatalf("verify converted faw4 failed: %s", errOut)
	}
	f5FromF4 := filepath.Join(dir, "from4.faw5")
	mustConvert("--to", "faw5", base+"-f4.faw", f5FromF4)
	arc := filepath.Join(dir, "out.fawarc")
	mustConvert("--to", "fawarc", base+".faw", arc)
	if st, err := os.Stat(arc); err != nil || st.Size() == 0 {
		t.Fatalf("fawarc output missing: %v", err)
	}
	backFromArc := filepath.Join(dir, "fromarc.faw5")
	mustConvert("--to", "faw5", arc, backFromArc)
	if code, _, errOut := cliTestRun("verify", backFromArc); code != cliExitOK {
		t.Fatalf("verify fawarc->faw5 failed: %s", errOut)
	}
	// Unpack round-trip and compare.
	unpacked := filepath.Join(dir, "unpacked")
	if code, _, errOut := cliTestRun("unpack", "-d", unpacked, backFromArc); code != cliExitOK {
		t.Fatalf("unpack converted archive failed: %s", errOut)
	}
	if got := string(cliRead(t, filepath.Join(unpacked, "source", "one.txt"))); !strings.HasPrefix(got, "convert-one-") {
		t.Fatalf("converted content mismatch")
	}
	// Overwrite protection and encrypted source password.
	if code, _, _ := cliTestRun("convert", "--to", "faw5", base+".zip", f5); code == cliExitOK {
		t.Fatalf("convert overwrote existing destination without --overwrite")
	}
	mustConvert("--to", "faw5", "--overwrite", base+".zip", f5)
	enc := filepath.Join(dir, "enc.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--password", "secret", "--skip-scan", "-o", enc, srcDir); code != cliExitOK {
		t.Fatalf("encrypted pack failed: %s", errOut)
	}
	if code, _, _ := cliTestRun("convert", "--to", "zip", enc, filepath.Join(dir, "wrong.zip")); code == cliExitOK {
		t.Fatalf("encrypted convert without password unexpectedly succeeded")
	}
	mustConvert("--to", "zip", "--password", "secret", enc, filepath.Join(dir, "right.zip"))
	mustConvert("--to", "faw5", "--output-password", "newpass", base+".zip", filepath.Join(dir, "newenc.faw5"))
	if code, _, _ := cliTestRun("list", filepath.Join(dir, "newenc.faw5")); code == cliExitOK {
		t.Fatalf("converted encrypted output is readable without password")
	}
	if code, _, errOut := cliTestRun("list", "--password", "newpass", filepath.Join(dir, "newenc.faw5")); code != cliExitOK {
		t.Fatalf("converted encrypted output list failed: %s", errOut)
	}
}

func TestCLIExtractLimits(t *testing.T) {
	dir := t.TempDir()
	srcDir := filepath.Join(dir, "src")
	a := filepath.Join(srcDir, "a.txt")
	b := filepath.Join(srcDir, "b.txt")
	c := filepath.Join(srcDir, "nested", "deep", "c.txt")
	cliWrite(t, a, bytes.Repeat([]byte("A"), 1100000))
	cliWrite(t, b, bytes.Repeat([]byte("B"), 1100000))
	cliWrite(t, c, []byte("deep"))
	archive := filepath.Join(dir, "limits.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--skip-scan", "-o", archive, srcDir); code != cliExitOK {
		t.Fatalf("pack failed: %s", errOut)
	}
	expectFail := func(flag, value, needle string) {
		t.Helper()
		dest := filepath.Join(dir, "out-"+flag)
		code, _, errOut := cliTestRun("unpack", "--"+flag, value, "-d", dest, archive)
		if code == cliExitOK {
			t.Fatalf("unpack with --%s=%s unexpectedly succeeded", flag, value)
		}
		if needle != "" && !strings.Contains(strings.ToLower(errOut), strings.ToLower(needle)) {
			t.Fatalf("unpack --%s error %q does not contain %q", flag, errOut, needle)
		}
		if _, err := os.Lstat(dest); !os.IsNotExist(err) {
			t.Fatalf("destination was published despite failed limit: %v", err)
		}
	}
	expectFail("max-files", "2", "")
	expectFail("max-total-mb", "1", "")
	expectFail("max-entry-mb", "1", "")
	expectFail("max-depth", "2", "глубок")
	okDest := filepath.Join(dir, "ok")
	if code, _, errOut := cliTestRun("unpack", "--max-files", "10", "--max-total-mb", "5", "--max-entry-mb", "3", "--max-depth", "8", "-d", okDest, archive); code != cliExitOK {
		t.Fatalf("unpack within limits failed: %s", errOut)
	}
	// ZIP archives use the same configurable limits.
	zipArchive := filepath.Join(dir, "limits.zip")
	if code, _, errOut := cliTestRun("pack", "--format", "zip", "--skip-scan", "-o", zipArchive, srcDir); code != cliExitOK {
		t.Fatalf("zip pack failed: %s", errOut)
	}
	zdest := filepath.Join(dir, "zip-out")
	if code, _, _ := cliTestRun("unpack", "--max-entry-mb", "1", "-d", zdest, zipArchive); code == cliExitOK {
		t.Fatalf("zip unpack ignored --max-entry-mb")
	}
	if _, err := os.Lstat(zdest); !os.IsNotExist(err) {
		t.Fatalf("zip destination published after failed limit")
	}
}

func TestCustomAVV7Evidence(t *testing.T) {
	res := avScanBytes(t, "eicar.com", []byte("X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*"), nil)
	if len(res.Findings) == 0 {
		t.Fatalf("EICAR was not detected")
	}
	f := res.Findings[0]
	if f.RuleID == "" || len(f.Evidence) == 0 {
		t.Fatalf("finding has no rule id/evidence: %+v", f)
	}
	if f.Snippet == "" || !strings.Contains(f.Snippet, "EICAR") {
		t.Fatalf("finding has no useful bounded snippet: %+v", f)
	}
}
