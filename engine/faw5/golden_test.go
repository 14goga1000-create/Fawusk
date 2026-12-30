package faw5_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"engine/v2/faw5"
)

func TestFaw5GoldenFixtures(t *testing.T) {
	for _, tc := range []struct {
		name string
		hash string
		pass []byte
		rec  bool
	}{
		{"golden_plain.faw5", "", nil, false},
		{"golden_encrypted.faw5", "", []byte("beta9-golden-pw"), true},
	} {
		p := filepath.Join("testdata", tc.name)
		a, err := faw5.Open(p, faw5.OpenOptions{Password: tc.pass})
		if err != nil {
			t.Fatalf("%s Open: %v", tc.name, err)
		}
		if tc.rec && (!a.HasRecovery() || a.RecoveryPercent() != 5) {
			t.Fatalf("%s recovery metadata missing", tc.name)
		}
		if err := a.Verify(); err != nil {
			t.Fatalf("%s Verify: %v", tc.name, err)
		}
		entries := a.Entries()
		if len(entries) != 7 {
			t.Fatalf("%s entries=%d want 7", tc.name, len(entries))
		}
		dirs := 0
		for _, e := range entries {
			if e.IsDir {
				dirs++
				if e.Size != 0 {
					t.Fatalf("%s dir %s size=%d want 0", tc.name, e.Name, e.Size)
				}
			}
		}
		if dirs != 5 {
			t.Fatalf("%s dirs=%d want 5", tc.name, dirs)
		}
		for name, want := range map[string]string{
			"root/top.txt":              "hello golden\n",
			"root/nested/deep/data.bin": "0123456789abcdef0123456789abcdef",
		} {
			rc, err := a.Open(name)
			if err != nil {
				t.Fatalf("%s open %s: %v", tc.name, name, err)
			}
			got, err := io.ReadAll(rc)
			rc.Close()
			if err != nil || string(got) != want {
				t.Fatalf("%s %s = %q, %v", tc.name, name, got, err)
			}
		}
		dst := t.TempDir()
		if err := a.ExtractTo(dst, faw5.ExtractOptions{}); err != nil {
			t.Fatalf("%s ExtractTo: %v", tc.name, err)
		}
		if b, err := os.ReadFile(filepath.Join(dst, "root", "top.txt")); err != nil || string(b) != "hello golden\n" {
			t.Fatalf("%s extracted top.txt = %q, %v", tc.name, b, err)
		}
		if st, err := os.Stat(filepath.Join(dst, "root", "empty")); err != nil || !st.IsDir() {
			t.Fatalf("%s extracted empty dir missing", tc.name)
		}
		a.Close()
	}
}

func TestFaw5GoldenEncryptedErrors(t *testing.T) {
	p := filepath.Join("testdata", "golden_encrypted.faw5")
	if _, err := faw5.Open(p, faw5.OpenOptions{}); !errors.Is(err, faw5.ErrPasswordRequired) {
		t.Fatalf("missing password err = %v", err)
	}
	if _, err := faw5.Open(p, faw5.OpenOptions{Password: []byte("wrong")}); !errors.Is(err, faw5.ErrPasswordWrong) {
		t.Fatalf("wrong password err = %v", err)
	}
}
