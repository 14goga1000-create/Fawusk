package rar

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestRAR5AESFixtureTamperedHeaderRejected(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/encrypted/rar5_aes.rar")
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), raw...)
	bad[38] ^= 0x01 // stored CRC32 MAC field; header CRC also protects the header
	path := filepath.Join(t.TempDir(), "badmac.rar")
	if err := os.WriteFile(path, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	rc, err := OpenReader(path, Options{Password: "FawuskTest123"})
	if err != nil {
		if errors.Is(err, ErrBadHeaderCRC) || errors.Is(err, ErrCorruptHeader) {
			return
		}
		t.Fatal(err)
	}
	defer rc.Close()
	if _, err := rc.Next(); err != nil {
		if errors.Is(err, ErrBadHeaderCRC) || errors.Is(err, ErrBadChecksum) {
			return
		}
		t.Fatalf("tampered header err=%v", err)
	}
	if _, err := io.ReadAll(rc); !errors.Is(err, ErrBadChecksum) {
		t.Fatalf("tampered MAC accepted: err=%v", err)
	}
}
