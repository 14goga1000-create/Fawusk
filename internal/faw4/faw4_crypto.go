package faw4

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"strings"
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

func faw4ValidateScryptParams(logN, r, p byte) error {
	bad := errors.New("Некорректные параметры scrypt FAW 4")
	if int(logN) < faw4ScryptMinLogN || int(logN) > faw4ScryptMaxLogN ||
		int(r) < faw4ScryptMinR || int(r) > faw4ScryptMaxR ||
		int(p) < faw4ScryptMinP || int(p) > faw4ScryptMaxP {
		return bad
	}
	n := uint64(1) << logN
	if n*uint64(r) > uint64(faw4ScryptMaxMem)/128 {
		return bad
	}
	if n*uint64(p) > uint64(faw4ScryptMaxWork) {
		return bad
	}
	return nil
}

func faw4Rotl32(v uint32, n uint) uint32 {
	return v<<n | v>>(32-n)
}

// faw4Salsa208 applies the 8-round Salsa20/8 core (with feed-forward) used
// by scrypt.
func faw4Salsa208(x *[16]uint32) {
	z := *x
	for i := 0; i < 8; i += 2 {
		z[4] ^= faw4Rotl32(z[0]+z[12], 7)
		z[8] ^= faw4Rotl32(z[4]+z[0], 9)
		z[12] ^= faw4Rotl32(z[8]+z[4], 13)
		z[0] ^= faw4Rotl32(z[12]+z[8], 18)

		z[9] ^= faw4Rotl32(z[5]+z[1], 7)
		z[13] ^= faw4Rotl32(z[9]+z[5], 9)
		z[1] ^= faw4Rotl32(z[13]+z[9], 13)
		z[5] ^= faw4Rotl32(z[1]+z[13], 18)

		z[14] ^= faw4Rotl32(z[10]+z[6], 7)
		z[2] ^= faw4Rotl32(z[14]+z[10], 9)
		z[6] ^= faw4Rotl32(z[2]+z[14], 13)
		z[10] ^= faw4Rotl32(z[6]+z[2], 18)

		z[3] ^= faw4Rotl32(z[15]+z[11], 7)
		z[7] ^= faw4Rotl32(z[3]+z[15], 9)
		z[11] ^= faw4Rotl32(z[7]+z[3], 13)
		z[15] ^= faw4Rotl32(z[11]+z[7], 18)

		z[1] ^= faw4Rotl32(z[0]+z[3], 7)
		z[2] ^= faw4Rotl32(z[1]+z[0], 9)
		z[3] ^= faw4Rotl32(z[2]+z[1], 13)
		z[0] ^= faw4Rotl32(z[3]+z[2], 18)

		z[6] ^= faw4Rotl32(z[5]+z[4], 7)
		z[7] ^= faw4Rotl32(z[6]+z[5], 9)
		z[4] ^= faw4Rotl32(z[7]+z[6], 13)
		z[5] ^= faw4Rotl32(z[4]+z[7], 18)

		z[11] ^= faw4Rotl32(z[10]+z[9], 7)
		z[8] ^= faw4Rotl32(z[11]+z[10], 9)
		z[9] ^= faw4Rotl32(z[8]+z[11], 13)
		z[10] ^= faw4Rotl32(z[9]+z[8], 18)

		z[12] ^= faw4Rotl32(z[15]+z[14], 7)
		z[13] ^= faw4Rotl32(z[12]+z[15], 9)
		z[14] ^= faw4Rotl32(z[13]+z[12], 13)
		z[15] ^= faw4Rotl32(z[14]+z[13], 18)
	}
	for i := 0; i < 16; i++ {
		x[i] += z[i]
	}
}

func faw4ScryptBlockMix(in, out []uint32, r int) {
	var x [16]uint32
	last := (2*r - 1) * 16
	copy(x[:], in[last:last+16])
	for i := 0; i < 2*r; i++ {
		base := i * 16
		for k := 0; k < 16; k++ {
			x[k] ^= in[base+k]
		}
		faw4Salsa208Opt(&x)
		dst := (i / 2) * 16
		if i&1 != 0 {
			dst = (r + i/2) * 16
		}
		copy(out[dst:dst+16], x[:])
	}
}

func faw4ScryptROMix(b []byte, n, r int) {
	words := 32 * r
	x := make([]uint32, words)
	y := make([]uint32, words)
	for i := 0; i < words; i++ {
		x[i] = binary.LittleEndian.Uint32(b[i*4:])
	}
	v := make([]uint32, n*words)
	for i := 0; i < n; i++ {
		copy(v[i*words:], x)
		faw4ScryptBlockMix(x, y, r)
		x, y = y, x
	}
	mask := uint32(n - 1)
	last := (2*r - 1) * 16
	for i := 0; i < n; i++ {
		j := int(x[last] & mask)
		vj := v[j*words : (j+1)*words]
		for k := 0; k < words; k++ {
			x[k] ^= vj[k]
		}
		faw4ScryptBlockMix(x, y, r)
		x, y = y, x
	}
	for i := 0; i < words; i++ {
		binary.LittleEndian.PutUint32(b[i*4:], x[i])
	}
	clear(x)
	clear(y)
	clear(v)
}

// faw4ScryptKey implements scrypt (RFC 7914) using PBKDF2-HMAC-SHA256 from the
// standard library and the Salsa20/8 BlockMix/ROMix above.
func faw4ScryptKey(password string, salt []byte, logN, r, p, dkLen int) ([]byte, error) {
	if logN < 1 || logN > 22 || r < 1 || r > 64 || p < 1 || p > 32 || dkLen < 1 || dkLen > 64 ||
		len(password) > faw4MaxPasswordLen {
		return nil, errors.New("Некорректные параметры scrypt FAW 4")
	}
	n := 1 << logN
	if uint64(n)*uint64(r) > (128<<20)/128 || uint64(n)*uint64(p) > 1<<22 {
		return nil, errors.New("Некорректные параметры scrypt FAW 4")
	}
	blockSize := 128 * r
	b, err := pbkdf2.Key(sha256.New, password, salt, 1, p*blockSize)
	if err != nil {
		return nil, err
	}
	defer clear(b)
	for i := 0; i < p; i++ {
		faw4ScryptROMix(b[i*blockSize:(i+1)*blockSize], n, r)
	}
	return pbkdf2.Key(sha256.New, password, b, 1, dkLen)
}

func faw4AllZero(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}

// faw4ApplyPackKDF fills the header KDF fields for a new encrypted archive.
// Empty KDF means the new default scrypt(N=2^15, r=8, p=1).
func faw4ApplyPackKDF(name string, hdr *faw4Header) error {
	hdr.KDF, hdr.KDFIterations, hdr.ScryptLogN, hdr.ScryptR, hdr.ScryptP = faw4KDFScrypt, 0, faw4ScryptLogN, faw4ScryptR, faw4ScryptP
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto", "scrypt":
		return nil
	case "pbkdf2", "pbkdf2-sha256":
		hdr.KDF, hdr.KDFIterations = faw4KDFPBKDF2, faw4KDFIterations
		hdr.ScryptLogN, hdr.ScryptR, hdr.ScryptP = 0, 0, 0
		return nil
	case "legacy", "pbkdf2-legacy":
		hdr.KDF, hdr.KDFIterations = faw4KDFLegacy, faw4KDFIterations
		hdr.ScryptLogN, hdr.ScryptR, hdr.ScryptP = 0, 0, 0
		return nil
	default:
		return errors.New("Неизвестный KDF FAW 4")
	}
}

func faw4DeriveHeaderKey(password string, hdr *faw4Header) ([]byte, error) {
	if hdr == nil || len(hdr.Salt) != 16 || faw4AllZero(hdr.Salt[:]) {
		return nil, errors.New("Повреждён заголовок FAW 4")
	}
	switch hdr.KDF {
	case faw4KDFLegacy, faw4KDFPBKDF2:
		if hdr.ScryptLogN != 0 || hdr.ScryptR != 0 || hdr.ScryptP != 0 {
			return nil, errors.New("Повреждён заголовок FAW 4")
		}
		return faw4DeriveKey(password, hdr.Salt[:], int(hdr.KDFIterations))
	case faw4KDFScrypt:
		if password == "" {
			return nil, errArchivePasswordRequired
		}
		if len(password) > faw4MaxPasswordLen {
			return nil, errors.New("Слишком длинный пароль архива")
		}
		if hdr.KDFIterations != 0 {
			return nil, errors.New("Повреждён заголовок FAW 4")
		}
		if e := faw4ValidateScryptParams(hdr.ScryptLogN, hdr.ScryptR, hdr.ScryptP); e != nil {
			return nil, e
		}
		return faw4ScryptKey(password, hdr.Salt[:], int(hdr.ScryptLogN), int(hdr.ScryptR), int(hdr.ScryptP), 32)
	default:
		return nil, errors.New("Неподдерживаемый KDF FAW 4")
	}
}

func faw4NewCipherFromKey(key []byte, base [8]byte) (*faw4Cipher, error) {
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

func newFAW4HeaderCipher(password string, hdr *faw4Header, base [8]byte) (*faw4Cipher, error) {
	key, e := faw4DeriveHeaderKey(password, hdr)
	if e != nil {
		return nil, e
	}
	return faw4NewCipherFromKey(key, base)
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
