package faw5

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
)

const metadataNonceIndex = ^uint32(0)

type cryptoContext struct {
	encrypted  bool
	key        []byte
	dedupKey   [32]byte
	keyed      bool
	nonceBase  [12]byte
	salt       [16]byte
	iterations uint32
}

func newCryptoContext(password []byte) (*cryptoContext, error) {
	if len(password) == 0 {
		return &cryptoContext{}, nil
	}
	c := &cryptoContext{encrypted: true, iterations: pbkdf2Iterations}
	if _, err := rand.Read(c.salt[:]); err != nil {
		return nil, err
	}
	if _, err := rand.Read(c.nonceBase[:]); err != nil {
		return nil, err
	}
	key, err := pbkdf2.Key(sha256.New, string(password), c.salt[:], int(c.iterations), 32)
	if err != nil {
		return nil, err
	}
	c.key = key
	c.keyed = true
	c.dedupKey = deriveDedupKey(key)
	return c, nil
}

func deriveDedupKey(key []byte) [32]byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("faw5-dedup-key"))
	var out [32]byte
	copy(out[:], mac.Sum(nil))
	return out
}

func (c *cryptoContext) hashChunk(raw []byte) [32]byte {
	if c != nil && c.encrypted && c.keyed {
		mac := hmac.New(sha256.New, c.dedupKey[:])
		mac.Write(raw)
		var out [32]byte
		copy(out[:], mac.Sum(nil))
		return out
	}
	return sha256.Sum256(raw)
}

func (c *cryptoContext) freshNonce() (*cryptoContext, error) {
	out := *c
	if _, err := rand.Read(out.nonceBase[:]); err != nil {
		return nil, err
	}
	return &out, nil
}

func putCryptoHeader(dst []byte, c *cryptoContext) {
	copy(dst[0:16], c.salt[:])
	copy(dst[16:28], c.nonceBase[:])
	mac := hmac.New(sha256.New, c.key)
	mac.Write([]byte("faw5-verifier"))
	copy(dst[28:60], mac.Sum(nil))
	binary.LittleEndian.PutUint32(dst[60:64], c.iterations)
}

func readCryptoHeader(b []byte, password []byte) (*cryptoContext, error) {
	if len(b) != CryptoHeaderSize {
		return nil, ErrCorrupt
	}
	iter := binary.LittleEndian.Uint32(b[60:64])
	if iter < 1000 || iter > 10_000_000 {
		return nil, ErrCorrupt
	}
	c := &cryptoContext{encrypted: true, iterations: iter}
	copy(c.salt[:], b[0:16])
	copy(c.nonceBase[:], b[16:28])
	i := binary.LittleEndian.Uint32(b[60:64])
	c.iterations = i
	if len(password) == 0 {
		return nil, ErrPasswordRequired
	}
	key, err := pbkdf2.Key(sha256.New, string(password), c.salt[:], int(iter), 32)
	if err != nil {
		return nil, err
	}
	c.key = key
	c.dedupKey = deriveDedupKey(key)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("faw5-verifier"))
	ver := mac.Sum(nil)
	if subtle.ConstantTimeCompare(ver, b[28:60]) != 1 {
		return nil, ErrPasswordWrong
	}
	return c, nil
}

func (c *cryptoContext) nonceFor(index uint32) []byte {
	n := make([]byte, 12)
	copy(n, c.nonceBase[:])
	binary.BigEndian.PutUint32(n[8:], index)
	return n
}

func (c *cryptoContext) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (c *cryptoContext) sealChunk(index uint32, plain []byte) ([]byte, error) {
	a, err := c.gcm()
	if err != nil {
		return nil, err
	}
	return a.Seal(nil, c.nonceFor(index), plain, nil), nil
}

func (c *cryptoContext) openChunk(index uint32, ct []byte) ([]byte, error) {
	if len(ct) < 16 {
		return nil, ErrCorrupt
	}
	a, err := c.gcm()
	if err != nil {
		return nil, err
	}
	pt, err := a.Open(nil, c.nonceFor(index), ct, nil)
	if err != nil {
		return nil, ErrCorrupt
	}
	return pt, nil
}

func (c *cryptoContext) sealMetadata(plain []byte) ([]byte, error) {
	a, err := c.gcm()
	if err != nil {
		return nil, err
	}
	return a.Seal(nil, c.nonceFor(metadataNonceIndex), plain, nil), nil
}

func (c *cryptoContext) openMetadata(ct []byte) ([]byte, error) {
	if len(ct) < 16 {
		return nil, ErrCorrupt
	}
	a, err := c.gcm()
	if err != nil {
		return nil, err
	}
	pt, err := a.Open(nil, c.nonceFor(metadataNonceIndex), ct, nil)
	if err != nil {
		return nil, ErrCorrupt
	}
	return pt, nil
}
