package faw5

import (
	"bytes"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"testing"
)

func TestCryptoPrimitivesParity(t *testing.T) {
	pass := []byte("correct horse battery staple")
	salt := []byte("0123456789abcdef")
	for _, iter := range []int{1, 2, 1000} {
		got := pbkdf2SHA256(pass, salt, iter, 32)
		want, err := pbkdf2.Key(sha256.New, string(pass), salt, iter, 32)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("pbkdf2 iter %d mismatch: %x != %x", iter, got, want)
		}
	}
	key := []byte("key material")
	data := []byte("payload for hmac")
	got := hmacSHA256(key, data)
	m := hmac.New(sha256.New, key)
	m.Write(data)
	want := m.Sum(nil)
	if !bytes.Equal(got[:], want) {
		t.Fatalf("hmac mismatch: %x != %x", got, want)
	}
	longKey := bytes.Repeat([]byte{0xab}, 100)
	got = hmacSHA256(longKey, data)
	m = hmac.New(sha256.New, longKey)
	m.Write(data)
	if !bytes.Equal(got[:], m.Sum(nil)) {
		t.Fatalf("hmac long key mismatch")
	}
	if sha256Sum(data) != sha256.Sum256(data) {
		t.Fatalf("sha256 mismatch")
	}
	if !ctEqual(got[:], got[:]) || ctEqual(got[:], want) {
		t.Fatalf("ctEqual broken")
	}
}
