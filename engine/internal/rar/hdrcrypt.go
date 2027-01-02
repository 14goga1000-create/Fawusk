package rar

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
)

type rawHdrReader struct{ v *volReader }

func (r rawHdrReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if r.v.pos == r.v.end {
		if err := r.v.fill(); err != nil {
			return 0, err
		}
	}
	n := copy(p, r.v.buf[r.v.pos:r.v.end])
	r.v.pos += n
	r.v.off += int64(n)
	return n, nil
}

func (v *volReader) hdrByte() (byte, error) {
	if v.hdrDec != nil {
		return v.hdrDec.ReadByte()
	}
	return v.rawHdrByte()
}

func (v *volReader) hdrFull(p []byte) error {
	if v.hdrDec == nil {
		return v.rawHdrFull(p)
	}
	total := 0
	for len(p) > 0 {
		n, err := v.hdrDec.Read(p)
		total += n
		p = p[n:]
		if err != nil {
			if err == io.EOF && total == 0 {
				return io.EOF
			}
			if err == io.EOF {
				return io.ErrUnexpectedEOF
			}
			return err
		}
	}
	return nil
}

func (a *archive5) beginEncryptedHeader(v *volReader) error {
	var iv [16]byte
	if err := v.rawHdrFull(iv[:]); err != nil {
		return err
	}
	v.hdrDec = newCBCDecryptReader(rawHdrReader{v}, a.hdrKey, iv)
	return nil
}

func (a *archive5) setupCryptHeader(data []byte) error {
	c := &cursor{b: data}
	ver, ok := c.vint()
	if !ok || ver != 0 {
		return fmt.Errorf("%w: bad crypt header", ErrCorruptHeader)
	}
	flags, ok := c.vint()
	if !ok || c.rem() < 1+16+8 {
		return fmt.Errorf("%w: short crypt header", ErrCorruptHeader)
	}
	kdf, _ := c.u8()
	salt := c.take(16)
	check := c.take(8)
	if flags&1 != 0 {
		if c.rem() < 4 {
			return fmt.Errorf("%w: short crypt checksum", ErrCorruptHeader)
		}
		csum := c.take(4)
		h := sha256.Sum256(check)
		if binary.LittleEndian.Uint32(csum) != binary.LittleEndian.Uint32(h[:4]) {
			return ErrBadHeaderCRC
		}
	}
	key, _, want, err := rar5DeriveKey(a.password, salt, int(kdf))
	if err != nil {
		return err
	}
	if !ctEqualBytes(want[:], check) {
		return ErrWrongPassword
	}
	a.hdrKey = key
	a.encryptedHeaders = true
	return nil
}
