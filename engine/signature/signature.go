package signature

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
)

var (
	ErrInvalidFormat    = errors.New("signature: invalid format")
	ErrInvalidSignature = errors.New("signature: invalid signature")
	ErrUnsupported      = errors.New("signature: unsupported algorithm")
)

// VerifyEd25519 verifies a raw Ed25519 signature over message.
func VerifyEd25519(publicKey, message, sig []byte) error {
	if len(publicKey) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return ErrInvalidFormat
	}
	if !ed25519.Verify(ed25519.PublicKey(publicKey), message, sig) {
		return ErrInvalidSignature
	}
	return nil
}

func minisignLines(text []byte) []string {
	lines := strings.Split(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func decodeBase64Line(lines []string) ([]byte, error) {
	for i, l := range lines {
		if strings.HasPrefix(l, "untrusted comment:") || strings.HasPrefix(l, "trusted comment:") || strings.HasPrefix(l, "comment:") {
			continue
		}
		if i == 0 && strings.Contains(l, " ") {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(l)
		if err == nil && len(b) > 0 {
			return b, nil
		}
	}
	return nil, ErrInvalidFormat
}

// ParseMinisignPublicKey parses raw 32-byte key or a minisign public key text.
func ParseMinisignPublicKey(publicKey []byte) (ed25519.PublicKey, [8]byte, error) {
	var id [8]byte
	if len(publicKey) == ed25519.PublicKeySize {
		return ed25519.PublicKey(append([]byte(nil), publicKey...)), id, nil
	}
	blob, err := decodeBase64Line(minisignLines(publicKey))
	if err != nil || len(blob) != 42 || (string(blob[:2]) != "Ed" && string(blob[:2]) != "ED") {
		return nil, id, ErrInvalidFormat
	}
	copy(id[:], blob[2:10])
	return ed25519.PublicKey(append([]byte(nil), blob[10:42]...)), id, nil
}

// VerifyMinisign verifies a raw Ed25519 signature or a minisign signature
// (both legacy "Ed" and prehashed BLAKE2b-512 "ED").
func VerifyMinisign(publicKey, message, sigText []byte) error {
	pub, keyID, err := ParseMinisignPublicKey(publicKey)
	if err != nil {
		return err
	}
	if len(sigText) == ed25519.SignatureSize {
		return VerifyEd25519(pub, message, sigText)
	}
	blob, err := decodeBase64Line(minisignLines(sigText))
	if err != nil || len(blob) != 74 {
		return ErrInvalidFormat
	}
	alg := string(blob[:2])
	if alg != "Ed" && alg != "ED" {
		return ErrUnsupported
	}
	if len(keyID) > 0 && [8]byte(blob[2:10]) != keyID {
		return ErrInvalidSignature
	}
	digest := message
	if alg == "ED" {
		h := blake2b512(message)
		digest = h[:]
	}
	if !ed25519.Verify(pub, digest, blob[10:74]) {
		return ErrInvalidSignature
	}
	return nil
}
