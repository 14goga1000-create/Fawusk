package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCLIEncryptedZipRead(t *testing.T) {
	for _, tc := range []struct{ name, file string }{
		{"zipcrypto", "testdata/enc_zipcrypto.zip"},
		{"aes256", "testdata/enc_aes256.zip"},
	} {
		abs, err := filepath.Abs(tc.file)
		if err != nil {
			t.Fatal(err)
		}
		if code, _, errOut := runCLI(t, "list", abs, "--password", "pw"); code != 0 {
			t.Fatalf("%s list code=%d stderr=%q", tc.name, code, errOut)
		}
		if code, _, errOut := runCLI(t, "verify", abs, "--password", "pw"); code != 0 {
			t.Fatalf("%s verify code=%d stderr=%q", tc.name, code, errOut)
		}
		dest := filepath.Join(t.TempDir(), "out")
		if code, _, errOut := runCLI(t, "unpack", abs, "--password", "pw", "-d", dest); code != 0 {
			t.Fatalf("%s unpack code=%d stderr=%q", tc.name, code, errOut)
		}
		got, err := os.ReadFile(filepath.Join(dest, "secret.txt"))
		if err != nil || string(got) != "encrypted zip payload for CLI\n" {
			t.Fatalf("%s content=%q err=%v", tc.name, got, err)
		}
		if code, _, _ := runCLI(t, "unpack", abs, "--password", "bad", "-d", filepath.Join(t.TempDir(), "bad")); code == 0 {
			t.Fatalf("%s unpack with wrong password succeeded", tc.name)
		}
	}
}
