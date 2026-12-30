package faw5

import (
	"bytes"
	"engine/v2/internal/checksum"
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
	hasher := checksum.NewSHA256()
	hasher.Write(hdr)
	if a.h.flags&flagEncrypted != 0 {
		hasher.Write(cryptoBytes)
	}
	hasher.Write(rawMeta)
	if !ctEqual(hasher.Sum(nil), trailer) {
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
	var scratch []byte
	for i := range a.chunks {
		raw, err := a.loadChunkInto(i, scratch)
		if err != nil {
			return err
		}
		scratch = raw[:0]
	}
	return nil
}

var _ io.Reader = (*entryReader)(nil)
