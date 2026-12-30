package faw5

import "engine/v2/internal/checksum"

func sha256Sum(data []byte) [32]byte {
	return checksum.Sum256(data)
}

func hmacSHA256(key []byte, parts ...[]byte) [32]byte {
	var k [64]byte
	if len(key) > 64 {
		sum := checksum.Sum256(key)
		copy(k[:], sum[:])
	} else {
		copy(k[:], key)
	}
	var ipad, opad [64]byte
	for i := 0; i < 64; i++ {
		ipad[i] = k[i] ^ 0x36
		opad[i] = k[i] ^ 0x5c
	}
	h := checksum.NewSHA256()
	h.Write(ipad[:])
	for _, p := range parts {
		h.Write(p)
	}
	inner := h.Sum(nil)
	h.Reset()
	h.Write(opad[:])
	h.Write(inner)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	if iter < 1 || keyLen <= 0 {
		return nil
	}
	out := make([]byte, 0, keyLen)
	var counter [4]byte
	for block := uint32(1); len(out) < keyLen; block++ {
		counter[0] = byte(block >> 24)
		counter[1] = byte(block >> 16)
		counter[2] = byte(block >> 8)
		counter[3] = byte(block)
		u := hmacSHA256(password, salt, counter[:])
		t := u
		for i := 1; i < iter; i++ {
			u = hmacSHA256(password, u[:])
			for j := 0; j < 32; j++ {
				t[j] ^= u[j]
			}
		}
		out = append(out, t[:]...)
	}
	return out[:keyLen]
}

func ctEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := range a {
		v |= a[i] ^ b[i]
	}
	return v == 0
}
