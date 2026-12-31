package zip

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestEncryptedZipRead(t *testing.T) {
	plain := []byte("secret payload hello encrypted zip")
	cases := []struct {
		name string
		aes  bool
		str  byte
	}{
		{"zipcrypto", false, 0},
		{"aes128", true, 1},
		{"aes192", true, 2},
		{"aes256", true, 3},
	}
	for _, tc := range cases {
		data := encZipStore(t, "secret.txt", plain, "pw", tc.aes, tc.str)
		r, err := NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(r.Files) != 1 || !r.Files[0].Encrypted {
			t.Fatalf("%s: metadata encrypted=%v", tc.name, r.Files)
		}
		if _, err := r.Files[0].Open(); !errors.Is(err, ErrEncrypted) {
			t.Fatalf("%s: Open without password err=%v", tc.name, err)
		}
		if _, err := r.Files[0].OpenPassword("bad"); !errors.Is(err, ErrPassword) {
			t.Fatalf("%s: bad password err=%v", tc.name, err)
		}
		rc, err := r.Files[0].OpenPassword("pw")
		if err != nil {
			t.Fatalf("%s: open: %v", tc.name, err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil || !bytes.Equal(got, plain) {
			t.Fatalf("%s: got=%q err=%v", tc.name, got, err)
		}
	}
}
