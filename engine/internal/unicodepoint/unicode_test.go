package unicodepoint

import (
	"math/rand"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestUTF8Parity(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 4000; i++ {
		b := make([]byte, rng.Intn(12))
		rng.Read(b)
		wr, wn := utf8.DecodeRune(b)
		gr, gn := DecodeRune(b)
		if wr != gr || wn != gn {
			t.Fatalf("DecodeRune(%x) got %d,%d want %d,%d", b, gr, gn, wr, wn)
		}
		if Valid(b) != utf8.Valid(b) || RuneCount(b) != utf8.RuneCount(b) {
			t.Fatalf("Valid/RuneCount mismatch on %x", b)
		}
		r := rune(rng.Intn(0x200000) - 0x1000)
		var p [8]byte
		want := utf8.AppendRune(nil, r)
		got := AppendRune(nil, r)
		if string(got) != string(want) || RuneLen(r) != utf8.RuneLen(r) {
			t.Fatalf("AppendRune(%x) got %x want %x", r, got, want)
		}
		n := EncodeRune(p[:], r)
		if string(p[:n]) != string(got) {
			t.Fatalf("EncodeRune(%x) mismatch", r)
		}
	}
}

func TestUTF16Parity(t *testing.T) {
	rng := rand.New(rand.NewSource(8))
	for i := 0; i < 3000; i++ {
		units := make([]uint16, rng.Intn(12))
		for j := range units {
			units[j] = uint16(rng.Intn(0x10000))
		}
		want := utf16.Decode(units)
		got := DecodeUTF16(units)
		if len(got) != len(want) {
			t.Fatalf("DecodeUTF16 len got %d want %d", len(got), len(want))
		}
		for k := range got {
			if got[k] != want[k] {
				t.Fatalf("DecodeUTF16[%d] got %x want %x", k, got[k], want[k])
			}
		}
		rs := make([]rune, rng.Intn(8))
		for j := range rs {
			rs[j] = rune(rng.Intn(0x120000) - 0x100)
		}
		we := utf16.Encode(rs)
		ge := EncodeUTF16(rs)
		if len(we) != len(ge) {
			t.Fatalf("EncodeUTF16 len mismatch")
		}
		for k := range ge {
			if ge[k] != we[k] {
				t.Fatalf("EncodeUTF16 mismatch")
			}
		}
	}
}
