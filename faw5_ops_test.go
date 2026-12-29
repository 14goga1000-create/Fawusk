package main

import (
	"bytes"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"engine/v2/faw5"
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

func TestCLIFAW5Volumes(t *testing.T) {
	dir := t.TempDir()
	rnd := rand.New(rand.NewSource(7))
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_"
	makePayload := func(n int) []byte {
		b := make([]byte, n)
		for i := range b {
			b[i] = alphabet[rnd.Intn(len(alphabet))]
		}
		return b
	}
	first := filepath.Join(dir, "first.txt")
	second := filepath.Join(dir, "second.txt")
	p1, p2 := makePayload(1300000), makePayload(1300000)
	cliWrite(t, first, p1)
	cliWrite(t, second, p2)
	archive := filepath.Join(dir, "parts.faw")
	code, out, errOut := cliTestRun("pack", "--format", "faw5", "--level", "1", "--codec", "store", "--volume-mb", "1", "-o", archive, first, second)
	if code != cliExitOK {
		t.Fatalf("pack volumes failed: %d %s", code, errOut)
	}
	if !strings.Contains(out, "Created:") || !strings.Contains(out, "volumes") {
		t.Fatalf("pack volumes output missing created/volumes: %s", out)
	}
	if _, err := os.Lstat(archive); !os.IsNotExist(err) {
		t.Fatalf("single-file archive unexpectedly exists for volume set")
	}
	if count := faw5.VolumeCount(archive); count < 2 {
		t.Fatalf("expected multiple volumes, got %d", count)
	}
	if code, _, _ := cliTestRun("pack", "--format", "faw5", "--volume-mb", "1", "--skip-scan", "-o", archive, first, second); code == cliExitOK {
		t.Fatalf("pack volumes overwrote existing volume set")
	}
	for _, p := range []string{archive, archive + ".001"} {
		if code, listOut, errOut := cliTestRun("list", p); code != cliExitOK {
			t.Fatalf("list %s failed: %s", p, errOut)
		} else if !strings.Contains(listOut, "first.txt") || !strings.Contains(listOut, "second.txt") {
			t.Fatalf("list %s missing entries:\n%s", p, listOut)
		}
		if code, _, errOut := cliTestRun("verify", p); code != cliExitOK {
			t.Fatalf("verify %s failed: %s", p, errOut)
		}
	}
	dest := filepath.Join(dir, "unpacked")
	if code, _, errOut := cliTestRun("unpack", "-d", dest, archive); code != cliExitOK {
		t.Fatalf("unpack volumes failed: %s", errOut)
	}
	if got := cliRead(t, filepath.Join(dest, "first.txt")); !bytes.Equal(got, p1) {
		t.Fatalf("first volume file content mismatch")
	}
	if got := cliRead(t, filepath.Join(dest, "second.txt")); !bytes.Equal(got, p2) {
		t.Fatalf("second volume file content mismatch")
	}
	// Removing a middle volume must fail verification, and restoring it must work.
	secondPart := archive + ".002"
	if faw5.VolumeCount(archive) >= 2 {
		part, err := os.ReadFile(secondPart)
		if err != nil {
			t.Fatalf("read second volume: %v", err)
		}
		if err := os.Remove(secondPart); err != nil {
			t.Fatalf("remove second volume: %v", err)
		}
		if code, _, _ := cliTestRun("verify", archive); code == cliExitOK {
			t.Fatalf("verify succeeded with a missing volume")
		}
		if err := os.WriteFile(secondPart, part, 0600); err != nil {
			t.Fatalf("restore second volume: %v", err)
		}
	}
	// Encrypted multi-volume archives need the password everywhere.
	enc := filepath.Join(dir, "encparts.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--level", "1", "--codec", "store", "--volume-mb", "1", "--password", "secret", "--skip-scan", "-o", enc, first, second); code != cliExitOK {
		t.Fatalf("encrypted volume pack failed: %s", errOut)
	}
	if code, _, _ := cliTestRun("list", enc); code == cliExitOK {
		t.Fatalf("encrypted volumes list without password succeeded")
	}
	if code, _, errOut := cliTestRun("verify", "--password", "secret", enc); code != cliExitOK {
		t.Fatalf("encrypted volume verify failed: %s", errOut)
	}
	encDest := filepath.Join(dir, "enc-unpacked")
	if code, _, errOut := cliTestRun("unpack", "--password", "secret", "-d", encDest, enc); code != cliExitOK {
		t.Fatalf("encrypted volume unpack failed: %s", errOut)
	}
	if got := cliRead(t, filepath.Join(encDest, "second.txt")); !bytes.Equal(got, p2) {
		t.Fatalf("encrypted volume content mismatch")
	}
}

func TestCLIFAW5Recovery(t *testing.T) {
	dir := t.TempDir()
	rnd := rand.New(rand.NewSource(11))
	payload := make([]byte, 300000)
	for i := range payload {
		payload[i] = byte('a' + rnd.Intn(26))
	}
	src := filepath.Join(dir, "data.txt")
	cliWrite(t, src, payload)
	flip := func(path string, off int64) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			t.Fatalf("open for flip: %v", err)
		}
		defer f.Close()
		b := make([]byte, 1)
		if _, err := f.ReadAt(b, off); err != nil {
			t.Fatalf("read for flip: %v", err)
		}
		b[0] ^= 0x5a
		if _, err := f.WriteAt(b, off); err != nil {
			t.Fatalf("write flip: %v", err)
		}
	}

	archive := filepath.Join(dir, "protected.faw")
	if code, out, errOut := cliTestRun("pack", "--format", "faw5", "--level", "1", "--codec", "store", "--recovery", "3", "-o", archive, src); code != cliExitOK {
		t.Fatalf("pack recovery failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := cliTestRun("repair", archive); code != cliExitOK || !strings.Contains(out, "intact") {
		t.Fatalf("intact repair: %d %s %s", code, out, errOut)
	}
	// Payload damage (after the 64-byte header) must be repaired in place.
	flip(archive, 90)
	if code, _, _ := cliTestRun("verify", archive); code == cliExitOK {
		t.Fatalf("verify passed after payload corruption")
	}
	repCode, repOut, repErr := cliTestRun("repair", archive)
	if repCode != cliExitOK || !strings.Contains(repOut, "Repaired:") {
		t.Fatalf("payload repair failed: %d %s %s", repCode, repOut, repErr)
	}
	if code, out, errOut := cliTestRun("verify", archive); code != cliExitOK {
		t.Fatalf("verify after payload repair failed: repair=%q verify=%q %s", repOut, out, errOut)
	}
	// Header damage must be recoverable from the duplicated header.
	flip(archive, 20)
	if code, _, _ := cliTestRun("verify", archive); code == cliExitOK {
		t.Fatalf("verify passed after header corruption")
	}
	if code, out, errOut := cliTestRun("repair", archive); code != cliExitOK || !strings.Contains(out, "Repaired:") {
		t.Fatalf("header repair failed: %d %s %s", code, out, errOut)
	}
	dest := filepath.Join(dir, "out")
	if code, _, errOut := cliTestRun("unpack", "-d", dest, archive); code != cliExitOK {
		t.Fatalf("unpack after repair failed: %s", errOut)
	}
	if got := cliRead(t, filepath.Join(dest, "data.txt")); !bytes.Equal(got, payload) {
		t.Fatalf("repaired payload mismatch")
	}

	// Encrypted archive with recovery: wrong/missing password must fail and not damage it.
	enc := filepath.Join(dir, "encrypted.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--level", "1", "--codec", "store", "--recovery", "5", "--password", "secret", "--skip-scan", "-o", enc, src); code != cliExitOK {
		t.Fatalf("encrypted recovery pack failed: %s", errOut)
	}
	flip(enc, 150)
	if code, _, _ := cliTestRun("repair", enc); code == cliExitOK {
		t.Fatalf("encrypted repair without password succeeded")
	}
	if code, _, _ := cliTestRun("repair", "--password", "wrong", enc); code == cliExitOK {
		t.Fatalf("encrypted repair with wrong password succeeded")
	}
	if code, out, errOut := cliTestRun("repair", "--password", "secret", enc); code != cliExitOK || !strings.Contains(out, "Repaired:") {
		t.Fatalf("encrypted repair failed: %d %s %s", code, out, errOut)
	}
	if code, _, errOut := cliTestRun("verify", "--password", "secret", enc); code != cliExitOK {
		t.Fatalf("encrypted verify after repair failed: %s", errOut)
	}
	encDest := filepath.Join(dir, "enc-out")
	if code, _, errOut := cliTestRun("unpack", "--password", "secret", "-d", encDest, enc); code != cliExitOK {
		t.Fatalf("encrypted unpack after repair failed: %s", errOut)
	}
	if got := cliRead(t, filepath.Join(encDest, "data.txt")); !bytes.Equal(got, payload) {
		t.Fatalf("encrypted repaired payload mismatch")
	}

	// Update must keep the recovery records usable.
	extra := filepath.Join(dir, "extra.txt")
	cliWrite(t, extra, []byte("added after update\n"))
	if code, out, errOut := cliTestRun("update", archive, "--add", "extra.txt="+extra); code != cliExitOK {
		t.Fatalf("update recovered archive failed: %s %s", out, errOut)
	}
	flip(archive, 90)
	if code, out, errOut := cliTestRun("repair", archive); code != cliExitOK || !strings.Contains(out, "Repaired:") {
		t.Fatalf("repair after update failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := cliTestRun("verify", archive); code != cliExitOK {
		t.Fatalf("verify after update+repair failed: %s %s", out, errOut)
	}
	dest2 := filepath.Join(dir, "out2")
	if code, _, errOut := cliTestRun("unpack", "-d", dest2, archive); code != cliExitOK {
		t.Fatalf("unpack after update+repair failed: %s", errOut)
	}
	if got := cliRead(t, filepath.Join(dest2, "extra.txt")); string(got) != "added after update\n" {
		t.Fatalf("extra.txt mismatch after update+repair")
	}

	// Archive without recovery data is reported honestly.
	plain := filepath.Join(dir, "plain.faw")
	if code, _, errOut := cliTestRun("pack", "--format", "faw5", "--skip-scan", "-o", plain, src); code != cliExitOK {
		t.Fatalf("plain pack failed: %s", errOut)
	}
	if code, _, errOut := cliTestRun("repair", plain); code == cliExitOK || !strings.Contains(errOut, "no recovery records") {
		t.Fatalf("repair without recovery records: %d %s", code, errOut)
	}
}

func TestCLIFAW5VolumesWithRecovery(t *testing.T) {
	dir := t.TempDir()
	rnd := rand.New(rand.NewSource(12))
	payload := make([]byte, 1300000)
	for i := range payload {
		payload[i] = byte('a' + rnd.Intn(26))
	}
	src := filepath.Join(dir, "big.txt")
	cliWrite(t, src, payload)
	base := filepath.Join(dir, "split.faw")
	code, out, errOut := cliTestRun("pack", "--format", "faw5", "--level", "1", "--codec", "store", "--recovery", "3", "--volume-mb", "1", "-o", base, src)
	if code != cliExitOK || !strings.Contains(out, "Created") {
		t.Fatalf("pack volume+recovery failed: %d %s %s", code, out, errOut)
	}
	if _, err := os.Stat(base + ".001"); err != nil {
		t.Fatalf("volume .001 missing: %v", err)
	}
	if code, out, errOut := cliTestRun("verify", base); code != cliExitOK {
		t.Fatalf("verify volume+recovery failed: %s %s", out, errOut)
	}
	dest := filepath.Join(dir, "out")
	if code, _, errOut := cliTestRun("unpack", "-d", dest, base); code != cliExitOK {
		t.Fatalf("unpack volume+recovery failed: %s", errOut)
	}
	if got := cliRead(t, filepath.Join(dest, "big.txt")); !bytes.Equal(got, payload) {
		t.Fatalf("volume+recovery content mismatch")
	}
	// Converting from a multi-volume source must work transparently.
	zipOut := filepath.Join(dir, "converted.zip")
	if code, out, errOut := cliTestRun("convert", "--to", "zip", base, zipOut); code != cliExitOK {
		t.Fatalf("convert volume source to zip failed: %s %s", out, errOut)
	}
	zipDest := filepath.Join(dir, "zip-out")
	if code, _, errOut := cliTestRun("unpack", "-d", zipDest, zipOut); code != cliExitOK {
		t.Fatalf("unpack converted zip failed: %s", errOut)
	}
	if got := cliRead(t, filepath.Join(zipDest, "big.txt")); !bytes.Equal(got, payload) {
		t.Fatalf("converted zip content mismatch")
	}
	// Converting to a multi-volume FAW 5 with recovery must also work.
	conv := filepath.Join(dir, "converted-vol.faw")
	if code, out, errOut := cliTestRun("convert", "--to", "faw5", "--level", "1", "--codec", "store", "--recovery", "3", "--volume-mb", "1", zipOut, conv); code != cliExitOK {
		t.Fatalf("convert zip to volume+recovery faw5 failed: %s %s", out, errOut)
	}
	if _, err := os.Stat(conv + ".001"); err != nil {
		t.Fatalf("converted volume .001 missing: %v", err)
	}
	if code, out, errOut := cliTestRun("verify", conv); code != cliExitOK {
		t.Fatalf("verify converted volume+recovery failed: %s %s", out, errOut)
	}
	// Flip one payload byte in the first volume: verification must reject it.
	f, err := os.OpenFile(base+".001", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 1)
	if _, err := f.ReadAt(b, 100); err != nil {
		f.Close()
		t.Fatal(err)
	}
	b[0] ^= 0x33
	if _, err := f.WriteAt(b, 100); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	if code, _, _ := cliTestRun("verify", base); code == cliExitOK {
		t.Fatalf("verify passed after volume corruption")
	}
	if code, out, errOut := cliTestRun("repair", base); code != cliExitOK || !strings.Contains(out, "Repaired:") {
		t.Fatalf("repair multi-volume set failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := cliTestRun("verify", base); code != cliExitOK {
		t.Fatalf("verify after multi-volume repair failed: %s %s", out, errOut)
	}
	repairedDest := filepath.Join(dir, "repaired-out")
	if code, _, errOut := cliTestRun("unpack", "-d", repairedDest, base); code != cliExitOK {
		t.Fatalf("unpack after multi-volume repair failed: %s", errOut)
	}
	if got := cliRead(t, filepath.Join(repairedDest, "big.txt")); !bytes.Equal(got, payload) {
		t.Fatalf("multi-volume repaired content mismatch")
	}
	extra := filepath.Join(dir, "extra.txt")
	cliWrite(t, extra, []byte("volume update\n"))
	if code, out, errOut := cliTestRun("update", base, "--add", "extra.txt="+extra); code != cliExitOK || !strings.Contains(out, "Updated") {
		t.Fatalf("update multi-volume archive failed: %d %s %s", code, out, errOut)
	}
	if _, err := os.Stat(base + ".001"); err != nil {
		t.Fatalf("volume set disappeared after update: %v", err)
	}
	if code, out, errOut := cliTestRun("verify", base); code != cliExitOK {
		t.Fatalf("verify after multi-volume update failed: %s %s", out, errOut)
	}
	updatedDest := filepath.Join(dir, "updated-out")
	if code, _, errOut := cliTestRun("unpack", "-d", updatedDest, base); code != cliExitOK {
		t.Fatalf("unpack after multi-volume update failed: %s", errOut)
	}
	if got := cliRead(t, filepath.Join(updatedDest, "big.txt")); !bytes.Equal(got, payload) {
		t.Fatalf("updated big.txt mismatch")
	}
	if got := cliRead(t, filepath.Join(updatedDest, "extra.txt")); string(got) != "volume update\n" {
		t.Fatalf("updated extra.txt mismatch")
	}
	// Update can also be addressed through the first volume path.
	if code, out, errOut := cliTestRun("update", base+".001", "--delete", "extra.txt"); code != cliExitOK || !strings.Contains(out, "Updated") {
		t.Fatalf("update via .001 failed: %d %s %s", code, out, errOut)
	}
	if code, out, errOut := cliTestRun("verify", base); code != cliExitOK {
		t.Fatalf("verify after update via .001 failed: %s %s", out, errOut)
	}
}
