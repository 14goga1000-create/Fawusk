package zip

import (
	"crypto/aes"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha1"
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func encZipStore(t *testing.T, name string, plain []byte, pass string, aesMode bool, strength byte) []byte {
	t.Helper()
	crc := crc32.ChecksumIEEE(plain)
	flags, method := uint16(1), uint16(0)
	var extra, payload []byte
	if aesMode {
		flags, method = 1, 99
		extra = []byte{1, 0x99, 7, 0, 2, 0, 'A', 'E', strength, 0, 0}
		keyLen := 8 * (int(strength) + 1)
		salt := make([]byte, keyLen/2)
		for i := range salt {
			salt[i] = byte(i + 1)
		}
		dk, err := pbkdf2.Key(sha1.New, pass, salt, 1000, 2*keyLen+2)
		if err != nil {
			t.Fatal(err)
		}
		block, err := aes.NewCipher(dk[:keyLen])
		if err != nil {
			t.Fatal(err)
		}
		ct := make([]byte, len(plain))
		var ctr, ks [16]byte
		ctr[0] = 1
		for off := 0; off < len(plain); off += 16 {
			block.Encrypt(ks[:], ctr[:])
			for i := 0; i < 16 && off+i < len(plain); i++ {
				ct[off+i] = plain[off+i] ^ ks[i]
			}
			for i := 0; i < 16; i++ {
				ctr[i]++
				if ctr[i] != 0 {
					break
				}
			}
		}
		m := hmac.New(sha1.New, dk[keyLen:2*keyLen])
		m.Write(ct)
		payload = append(append(append(salt, dk[2*keyLen], dk[2*keyLen+1]), ct...), m.Sum(nil)[:10]...)
	} else {
		k0, k1, k2 := uint32(0x12345678), uint32(0x23456789), uint32(0x34567890)
		var tab [256]uint32
		for i := 0; i < 256; i++ {
			c := uint32(i)
			for j := 0; j < 8; j++ {
				if c&1 != 0 {
					c = (c >> 1) ^ 0xedb88320
				} else {
					c >>= 1
				}
			}
			tab[i] = c
		}
		update := func(c byte) {
			k0 = tab[byte(k0)^c] ^ (k0 >> 8)
			k1 = (k1+uint32(c))*134775813 + 1
			k2 = tab[byte(k2)^byte(k1>>24)] ^ (k2 >> 8)
		}
		enc := func(b byte) byte {
			t := k1 | 2
			d := byte((t * (t ^ 1)) >> 8)
			update(b)
			return b ^ d
		}
		for i := 0; i < len(pass); i++ {
			update(pass[i])
		}
		hdr := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, byte(crc >> 24)}
		for _, b := range hdr {
			payload = append(payload, enc(b))
		}
		for _, b := range plain {
			payload = append(payload, enc(b))
		}
	}
	h := make([]byte, 30)
	binary.LittleEndian.PutUint32(h[0:], 0x04034b50)
	binary.LittleEndian.PutUint16(h[4:], 20)
	binary.LittleEndian.PutUint16(h[6:], flags)
	binary.LittleEndian.PutUint16(h[8:], method)
	binary.LittleEndian.PutUint16(h[12:], 0x21)
	binary.LittleEndian.PutUint32(h[14:], crc)
	binary.LittleEndian.PutUint32(h[18:], uint32(len(payload)))
	binary.LittleEndian.PutUint32(h[22:], uint32(len(plain)))
	binary.LittleEndian.PutUint16(h[26:], uint16(len(name)))
	binary.LittleEndian.PutUint16(h[28:], uint16(len(extra)))
	local := append(append(append(h, name...), extra...), payload...)
	c := make([]byte, 46)
	binary.LittleEndian.PutUint32(c[0:], 0x02014b50)
	binary.LittleEndian.PutUint16(c[4:], 0x031E)
	binary.LittleEndian.PutUint16(c[6:], 20)
	binary.LittleEndian.PutUint16(c[8:], flags)
	binary.LittleEndian.PutUint16(c[10:], method)
	binary.LittleEndian.PutUint16(c[14:], 0x21)
	binary.LittleEndian.PutUint32(c[16:], crc)
	binary.LittleEndian.PutUint32(c[20:], uint32(len(payload)))
	binary.LittleEndian.PutUint32(c[24:], uint32(len(plain)))
	binary.LittleEndian.PutUint16(c[28:], uint16(len(name)))
	binary.LittleEndian.PutUint16(c[30:], uint16(len(extra)))
	central := append([]byte{}, c...)
	central = append(central, name...)
	central = append(central, extra...)
	e := make([]byte, 22)
	binary.LittleEndian.PutUint32(e[0:], 0x06054b50)
	binary.LittleEndian.PutUint16(e[8:], 1)
	binary.LittleEndian.PutUint16(e[10:], 1)
	binary.LittleEndian.PutUint32(e[12:], uint32(len(central)))
	binary.LittleEndian.PutUint32(e[16:], uint32(len(local)))
	return append(append(local, central...), e...)
}
