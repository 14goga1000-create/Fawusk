package rar

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

// rar5DeriveKey implements the RAR5 PBKDF2-HMAC-SHA256 variant returning the
// 32-byte AES key and the 8-byte password check value.
func rar5DeriveKey(password string, salt []byte, kdfCount int) ([32]byte, [32]byte, [8]byte, error) {
	var key [32]byte
	var hashKey [32]byte
	var check [8]byte
	if kdfCount < 0 || kdfCount > 24 {
		return key, hashKey, check, errors.New("rar: invalid KDF count")
	}
	count := 1 << uint(kdfCount)
	h := hmac.New(sha256.New, []byte(password))
	msg := make([]byte, len(salt)+4)
	copy(msg, salt)
	msg[len(salt)+3] = 1
	h.Write(msg)
	u := h.Sum(nil)
	fn := append([]byte(nil), u...)
	for i := 1; i < count; i++ {
		h.Reset()
		h.Write(u)
		u = h.Sum(nil)
		for j := range fn {
			fn[j] ^= u[j]
		}
	}
	copy(key[:], fn)
	for i := 0; i < 16; i++ {
		h.Reset()
		h.Write(u)
		u = h.Sum(nil)
		for j := range fn {
			fn[j] ^= u[j]
		}
	}
	copy(hashKey[:], fn)
	for i := 0; i < 16; i++ {
		h.Reset()
		h.Write(u)
		u = h.Sum(nil)
		for j := range fn {
			fn[j] ^= u[j]
		}
	}
	for i := 0; i < 32; i++ {
		check[i%8] ^= fn[i]
	}
	return key, hashKey, check, nil
}

func rar5MAC(hashKey [32]byte, crc uint32) uint32 {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], crc)
	m := hmac.New(sha256.New, hashKey[:])
	m.Write(raw[:])
	d := m.Sum(nil)
	var out uint32
	for i := 0; i < len(d); i++ {
		out ^= uint32(d[i]) << uint((i&3)*8)
	}
	return out
}

func ctEqualBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := range a {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

type cbcDecryptReader struct {
	src  io.Reader
	mode cipher.BlockMode
	buf  []byte
}

func newCBCDecryptReader(src io.Reader, key [32]byte, iv [16]byte) *cbcDecryptReader {
	block, _ := aes.NewCipher(key[:])
	return &cbcDecryptReader{src: src, mode: cipher.NewCBCDecrypter(block, iv[:])}
}

func (c *cbcDecryptReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(c.buf) == 0 {
		blk := make([]byte, aes.BlockSize)
		if _, err := io.ReadFull(c.src, blk); err != nil {
			return 0, err
		}
		c.mode.CryptBlocks(blk, blk)
		c.buf = blk
	}
	n := copy(p, c.buf)
	c.buf = c.buf[n:]
	return n, nil
}

func (c *cbcDecryptReader) ReadByte() (byte, error) {
	var b [1]byte
	n, err := c.Read(b[:])
	if n == 1 {
		return b[0], nil
	}
	if err == nil {
		err = io.EOF
	}
	return 0, err
}
