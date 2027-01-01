package sevenzip

import (
	"crypto/sha256"
	"encoding/binary"
	"unicode/utf16"
)

func sevenZipAESKey(password string, cycles byte, salt []byte) []byte {
	units := utf16.Encode([]rune(password))
	pw := make([]byte, len(units)*2)
	for i, u := range units {
		pw[2*i] = byte(u)
		pw[2*i+1] = byte(u >> 8)
	}
	buf := make([]byte, len(salt)+len(pw)+8)
	copy(buf, salt)
	copy(buf[len(salt):], pw)
	total := uint64(1) << cycles
	h := sha256.New()
	var ctr [8]byte
	for i := uint64(0); i < total; i++ {
		binary.LittleEndian.PutUint64(ctr[:], i)
		h.Write(buf[:len(buf)-8])
		h.Write(ctr[:])
	}
	return h.Sum(nil)[:32]
}
