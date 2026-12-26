package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/binary"
	"errors"
)

var errFAW4Cipher = errors.New("FAW 4: ошибка аутентификации кадра")

type faw4Cipher struct {
	aead cipher.AEAD
	base [8]byte
}

func faw4DeriveKey(password string, salt []byte, iterations int) ([]byte, error) {
	if password == "" {
		return nil, errArchivePasswordRequired
	}
	if len(password) > faw4MaxPasswordLen {
		return nil, errors.New("Слишком длинный пароль архива")
	}
	if len(salt) != 16 {
		return nil, errors.New("Некорректная соль FAW 4")
	}
	if iterations < faw4MinKDFIters || iterations > faw4MaxKDFIters {
		return nil, errors.New("Повреждён заголовок FAW 4")
	}
	return pbkdf2.Key(sha256.New, password, salt, iterations, 32)
}

func faw4ValidCipherFrame(typ byte, counter uint32) bool {
	switch typ {
	case faw4FrameData:
		return counter != faw4CatalogueCounter
	case faw4FrameCatalogue:
		return counter == faw4CatalogueCounter
	default:
		return false
	}
}

func newFAW4Cipher(password string, salt []byte, iterations int, base [8]byte) (*faw4Cipher, error) {
	if len(salt) != 16 {
		return nil, errors.New("Некорректная соль FAW 4")
	}
	zero := true
	for _, b := range salt {
		if b != 0 {
			zero = false
			break
		}
	}
	if zero {
		return nil, errors.New("Повреждён заголовок FAW 4")
	}
	key, e := faw4DeriveKey(password, salt, iterations)
	if e != nil {
		return nil, e
	}
	block, e := aes.NewCipher(key)
	clear(key)
	if e != nil {
		return nil, e
	}
	aead, e := cipher.NewGCM(block)
	if e != nil {
		return nil, e
	}
	return &faw4Cipher{aead: aead, base: base}, nil
}

func faw4FrameNonce(base [8]byte, counter uint32) [12]byte {
	var n [12]byte
	copy(n[:8], base[:])
	binary.LittleEndian.PutUint32(n[8:12], counter)
	return n
}

func faw4FrameAAD(header []byte, typ byte, counter uint32) []byte {
	aad := make([]byte, 0, len(header)+5)
	aad = append(aad, header...)
	aad = append(aad, typ)
	var c [4]byte
	binary.LittleEndian.PutUint32(c[:], counter)
	aad = append(aad, c[:]...)
	return aad
}

func (c *faw4Cipher) sealFrame(header []byte, typ byte, counter uint32, plaintext []byte) ([]byte, error) {
	if !faw4ValidCipherFrame(typ, counter) {
		return nil, errors.New("FAW 4: недопустимый номер кадра шифрования")
	}
	nonce := faw4FrameNonce(c.base, counter)
	aad := faw4FrameAAD(header, typ, counter)
	var out []byte
	if cap(plaintext) >= len(plaintext)+c.aead.Overhead() {
		out = c.aead.Seal(plaintext[:0], nonce[:], plaintext, aad)
	} else {
		out = make([]byte, 0, len(plaintext)+c.aead.Overhead())
		out = c.aead.Seal(out, nonce[:], plaintext, aad)
	}
	return out, nil
}

func (c *faw4Cipher) openFrame(header []byte, typ byte, counter uint32, ciphertext []byte) ([]byte, error) {
	if !faw4ValidCipherFrame(typ, counter) || len(ciphertext) < c.aead.Overhead() {
		return nil, errFAW4Cipher
	}
	nonce := faw4FrameNonce(c.base, counter)
	aad := faw4FrameAAD(header, typ, counter)
	out, e := c.aead.Open(nil, nonce[:], ciphertext, aad)
	if e != nil {
		return nil, errFAW4Cipher
	}
	return out, nil
}
