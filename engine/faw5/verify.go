package faw5

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"io"
	"io/fs"
)

// Verify checks the trailer hash, metadata consistency and every unique chunk
// payload (including decryption, decoding and SHA-256 of decoded bytes).
func (a *Archive) Verify() error {
	if a == nil || a.closed {
		return fs.ErrClosed
	}
	hdr := make([]byte, HeaderSize)
	if err := readAtExact(a.ra, 0, hdr); err != nil {
		return err
	}
	if !bytes.Equal(hdr, a.hdrBytes) {
		return ErrCorrupt
	}
	var cryptoBytes []byte
	if a.h.flags&flagEncrypted != 0 {
		cryptoBytes = make([]byte, CryptoHeaderSize)
		if err := readAtExact(a.ra, HeaderSize, cryptoBytes); err != nil {
			return err
		}
		if !bytes.Equal(cryptoBytes, a.cryptoBytes) {
			return ErrCorrupt
		}
	}
	rawMeta := make([]byte, a.metaLen)
	if err := readAtExact(a.ra, a.metaStart, rawMeta); err != nil {
		return err
	}
	trailer := make([]byte, TrailerSize)
	trailerEnd := a.size
	if a.recovery != nil {
		trailerEnd = int64(a.recovery.footer.mainSize)
	}
	if err := readAtExact(a.ra, trailerEnd-TrailerSize, trailer); err != nil {
		return err
	}
	hasher := sha256.New()
	hasher.Write(hdr)
	if a.h.flags&flagEncrypted != 0 {
		hasher.Write(cryptoBytes)
	}
	hasher.Write(rawMeta)
	if subtle.ConstantTimeCompare(hasher.Sum(nil), trailer) != 1 {
		return ErrCorrupt
	}
	if a.h.flags&flagEncrypted != 0 {
		plain, err := a.crypto.openMetadata(rawMeta)
		if err != nil {
			return err
		}
		if !bytes.Equal(plain, a.metaPlain) {
			return ErrCorrupt
		}
	} else if !bytes.Equal(rawMeta, a.metaPlain) {
		return ErrCorrupt
	}
	for i := range a.chunks {
		if _, err := a.loadChunk(i); err != nil {
			return err
		}
	}
	return nil
}

var _ io.Reader = (*entryReader)(nil)
