package faw5

import "engine/v2/internal/checksum"

func sha256Sum(data []byte) [32]byte {
	return checksum.Sum256(data)
}

type hmacSHA256State struct {
	ipad checksum.SHA256
	opad checksum.SHA256
}

func newHMACSHA256(key []byte) hmacSHA256State {
	var k [64]byte
	if len(key) > 64 {
		sum := checksum.Sum256(key)
		copy(k[:], sum[:])
	} else {
		copy(k[:], key)
	}
	var pad [64]byte
	h := checksum.NewSHA256()
	for i := 0; i < 64; i++ {
		pad[i] = k[i] ^ 0x36
	}
	h.Write(pad[:])
	ipad := *h
	h.Reset()
	for i := 0; i < 64; i++ {
		pad[i] = k[i] ^ 0x5c
	}
	h.Write(pad[:])
	opad := *h
	return hmacSHA256State{ipad: ipad, opad: opad}
}

func (s hmacSHA256State) sum(parts ...[]byte) [32]byte {
	d := s.ipad
	for _, p := range parts {
		d.Write(p)
	}
	var innerBuf [32]byte
	inner := d.Sum(innerBuf[:0])
	o := s.opad
	o.Write(inner)
	var outBuf [32]byte
	copy(outBuf[:], o.Sum(outBuf[:0]))
	return outBuf
}

func hmacSHA256(key []byte, parts ...[]byte) [32]byte {
	return newHMACSHA256(key).sum(parts...)
}

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	if iter < 1 || keyLen <= 0 {
		return nil
	}
	ctx := newHMACSHA256(password)
	out := make([]byte, 0, keyLen)
	var counter [4]byte
	for block := uint32(1); len(out) < keyLen; block++ {
		counter[0] = byte(block >> 24)
		counter[1] = byte(block >> 16)
		counter[2] = byte(block >> 8)
		counter[3] = byte(block)
		u := ctx.sum(salt, counter[:])
		t := u
		for i := 1; i < iter; i++ {
			u = ctx.sum(u[:])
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
