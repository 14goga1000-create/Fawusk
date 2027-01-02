package rar

import (
	"errors"
	"os"
	"testing"
)

func TestCryptHeaderRejectsMissingChecksum(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/encrypted/rar5_aes_headers.rar")
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 46 {
		t.Fatal("fixture too short")
	}
	body := raw[15:42] // version..PswCheck, without 4-byte checksum
	a := &archive5{password: "FawuskTest123"}
	if err := a.setupCryptHeader(body); !errors.Is(err, ErrCorruptHeader) {
		t.Fatalf("truncated crypt header err=%v want ErrCorruptHeader", err)
	}
	full := &archive5{password: "FawuskTest123"}
	if err := full.setupCryptHeader(raw[15:46]); err != nil {
		t.Fatalf("valid crypt header rejected: %v", err)
	}
}
