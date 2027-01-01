package sevenzip

import (
	"crypto/aes"
	"crypto/cipher"
	"fmt"
)

func decodeSevenZipAES(props []byte, inputs [][]byte, outSize uint64, password string) ([]byte, error) {
	if len(inputs) != 1 || len(props) < 2 {
		return nil, coderShapeErr("7zAES")
	}
	if password == "" {
		return nil, &ReadError{Encrypted: true, Err: ErrEncrypted}
	}
	first := props[0]
	cycles := first & 0x3f
	if cycles > 24 {
		return nil, coderShapeErr("7zAES")
	}
	saltSize := int((first >> 7) & 1)
	ivSize := int((first >> 6) & 1)
	second := props[1]
	saltSize += int(second >> 4)
	ivSize += int(second & 0x0f)
	if len(props) != 2+saltSize+ivSize || ivSize > 16 {
		return nil, coderShapeErr("7zAES")
	}
	salt := props[2 : 2+saltSize]
	iv := make([]byte, 16)
	copy(iv, props[2+saltSize:2+saltSize+ivSize])
	key := sevenZipAESKey(password, cycles, salt)
	in := inputs[0]
	if len(in) == 0 || len(in)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("%w: 7zAES input not block aligned", ErrCorrupt)
	}
	if outSize > uint64(len(in)) {
		return nil, fmt.Errorf("%w: 7zAES output too large", ErrCorrupt)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(in))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, in)
	return out[:outSize], nil
}
