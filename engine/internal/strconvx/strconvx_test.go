package strconvx

import (
	"math/rand"
	"strconv"
	"testing"
)

func TestParseParity(t *testing.T) {
	rng := rand.New(rand.NewSource(99))
	digits := "0123456789abcdefXYZ+-_"
	for iter := 0; iter < 6000; iter++ {
		n := rng.Intn(14)
		b := make([]byte, n)
		for i := range b {
			b[i] = digits[rng.Intn(len(digits))]
		}
		s := string(b)
		if rng.Intn(8) == 0 {
			s = []string{"0x", "0b", "0o", "-0x", "+"}[rng.Intn(5)] + s
		}
		bases := []int{0, 2, 8, 10, 16, 36}
		base := bases[rng.Intn(len(bases))]
		bits := []int{0, 8, 16, 32, 64}[rng.Intn(5)]
		want, werr := strconv.ParseUint(s, base, bits)
		got, gerr := ParseUint(s, base, bits)
		if (werr != nil) != (gerr != nil) || (werr == nil && want != got) {
			t.Fatalf("ParseUint(%q,%d,%d) got %d,%v want %d,%v", s, base, bits, got, gerr, want, werr)
		}
		wanti, werri := strconv.ParseInt(s, base, bits)
		goti, gerri := ParseInt(s, base, bits)
		if (werri != nil) != (gerri != nil) || (werri == nil && wanti != goti) {
			t.Fatalf("ParseInt(%q,%d,%d) got %d,%v want %d,%v", s, base, bits, goti, gerri, wanti, werri)
		}
		wa, we := strconv.Atoi(s)
		ga, ge := Atoi(s)
		if (we != nil) != (ge != nil) || (we == nil && wa != ga) {
			t.Fatalf("Atoi(%q) got %d,%v want %d,%v", s, ga, ge, wa, we)
		}
	}
}
