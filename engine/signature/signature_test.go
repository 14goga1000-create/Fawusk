package signature

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
)

func TestBlake2b512Vector(t *testing.T) {
	h := blake2b512([]byte("abc"))
	want := "ba80a53f981c4d0d6a2797b69f12f6e94c212f14685ac4b74b12bb6fdbffa2d17d87c5392aab792dc252d5de4533cc9518d38aa8dbf1925ab92386edd4009923"
	if got := hex.EncodeToString(h[:]); got != want {
		t.Fatalf("blake2b512(abc) = %s", got)
	}
}

func TestMinisignVerify(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	pubText := []byte("untrusted comment: test\n" + base64.StdEncoding.EncodeToString(append(append([]byte("Ed"), id...), pub...)) + "\n")
	msg := []byte("update manifest payload")
	for _, tc := range []struct {
		alg string
		in  []byte
	}{
		{"Ed", msg},
		{"ED", func() []byte { h := blake2b512(msg); return h[:] }()},
	} {
		sig := ed25519.Sign(priv, tc.in)
		blob := append(append([]byte(tc.alg), id...), sig...)
		sigText := []byte("untrusted comment: sig\n" + base64.StdEncoding.EncodeToString(blob) + "\ntrusted comment: ok\n")
		if err := VerifyMinisign(pubText, msg, sigText); err != nil {
			t.Fatalf("%s verify: %v", tc.alg, err)
		}
		if err := VerifyMinisign(pubText, []byte("tampered"), sigText); !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("%s tamper err=%v", tc.alg, err)
		}
	}
	if err := VerifyEd25519(pub, msg, ed25519.Sign(priv, msg)); err != nil {
		t.Fatal(err)
	}
	if err := VerifyEd25519(pub, []byte("x"), ed25519.Sign(priv, msg)); !errors.Is(err, ErrInvalidSignature) {
		t.Fatal("expected invalid")
	}
	if _, _, err := ParseMinisignPublicKey([]byte("bad")); !errors.Is(err, ErrInvalidFormat) {
		t.Fatal("expected format error")
	}
}
