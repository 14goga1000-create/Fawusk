package checksum

import (
	stdsha "crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math/rand"
	"testing"
)

// scalarSum256 mirrors the SHA256 streaming/padding logic while calling the
// scalar Go block compressor directly, so the fallback can be validated even
// on machines where the SHA-NI path is selected by default.
func scalarSum256(data []byte) [SHA256Size]byte {
	var h [8]uint32
	h = [8]uint32{
		0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a,
		0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
	}
	p := data
	for len(p) >= SHA256BlockSize {
		sha256BlockGo(&h, p[:SHA256BlockSize])
		p = p[SHA256BlockSize:]
	}
	buf := make([]byte, 0, 128)
	buf = append(buf, p...)
	buf = append(buf, 0x80)
	for len(buf)%SHA256BlockSize != 56 {
		buf = append(buf, 0)
	}
	var lenbuf [8]byte
	binary.BigEndian.PutUint64(lenbuf[:], uint64(len(data))<<3)
	buf = append(buf, lenbuf[:]...)
	sha256BlocksGo(&h, buf[:len(buf)&^63])
	var out [SHA256Size]byte
	for i, v := range h {
		binary.BigEndian.PutUint32(out[4*i:], v)
	}
	return out
}

func TestSHA256ScalarFallbackParity(t *testing.T) {
	lengths := []int{0, 1, 2, 54, 55, 56, 57, 63, 64, 65, 119, 120, 127, 128, 129, 167, 168, 191, 192, 255, 256, 1000, 65536, 65537}
	rng := rand.New(rand.NewSource(20261221))
	for _, n := range lengths {
		data := make([]byte, n)
		for i := range data {
			data[i] = byte(rng.Intn(256))
		}
		want := stdsha.Sum256(data)
		got := scalarSum256(data)
		if got != want {
			t.Fatalf("len=%d: scalar fallback = %x, want %x", n, got, want)
		}
		if gotPublic := Sum256(data); gotPublic != want {
			t.Fatalf("len=%d: public Sum256 = %x, want %x", n, gotPublic, want)
		}
	}

	// Large random streaming input through the public API.
	big := make([]byte, 3*(1<<20)+12345)
	for i := range big {
		big[i] = byte(rng.Intn(256))
	}
	want := stdsha.Sum256(big)
	h := NewSHA256()
	for p := big; len(p) > 0; {
		k := 1 + rng.Intn(5000)
		if k > len(p) {
			k = len(p)
		}
		if _, err := h.Write(p[:k]); err != nil {
			t.Fatalf("Write error: %v", err)
		}
		p = p[k:]
	}
	if got := h.Sum(nil); string(got) != string(want[:]) {
		t.Fatalf("streaming 3MiB+: got %x, want %x", got, want)
	}
}

func TestSHA256KnownVectorsBothImplementations(t *testing.T) {
	cases := []struct {
		name string
		in   []byte
		want string
	}{
		{"empty", nil, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"abc", []byte("abc"), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
	}
	for _, c := range cases {
		raw, err := hex.DecodeString(c.want)
		if err != nil || len(raw) != SHA256Size {
			t.Fatalf("%s: bad test vector: %v", c.name, err)
		}
		var want [SHA256Size]byte
		copy(want[:], raw)
		gotStd := stdsha.Sum256(c.in)
		if Sum256(c.in) != want || scalarSum256(c.in) != want || gotStd != want {
			t.Fatalf("%s: digest mismatch", c.name)
		}
	}
}
