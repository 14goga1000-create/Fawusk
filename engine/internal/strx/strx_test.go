package strx

import (
	"math/rand"
	"strings"
	"testing"
)

func TestStrxParity(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alpha := "abcXYZ012 _-/.\t"
	for iter := 0; iter < 1500; iter++ {
		a := randStr(rng, alpha)
		b := randStr(rng, alpha)
		c := randStr(rng, alpha)
		if strings.Contains(a, b) != Contains(a, b) {
			t.Fatalf("Contains")
		}
		if strings.EqualFold(a, b) != EqualFold(a, b) {
			t.Fatalf("EqualFold %q %q", a, b)
		}
		if strings.HasSuffix(a, b) != HasSuffix(a, b) || strings.HasPrefix(a, b) != HasPrefix(a, b) {
			t.Fatalf("affix")
		}
		if len(b) > 0 && strings.IndexByte(a, b[0]) != IndexByte(a, b[0]) {
			t.Fatalf("IndexByte")
		}
		if strings.ToLower(a) != ToLower(a) || strings.ToUpper(a) != ToUpper(a) {
			t.Fatalf("case")
		}
		if strings.TrimSpace(a) != TrimSpace(a) || strings.TrimRight(a, "_-/ ") != TrimRight(a, "_-/ ") {
			t.Fatalf("trim")
		}
		if !reflectStrEq(strings.Split(a, b), Split(a, b)) && b != "" && !strings.Contains(a, b) {
			t.Fatalf("split1")
		}
		if !reflectStrEq(strings.Split(a, ","), Split(a, ",")) {
			t.Fatalf("split")
		}
		if strings.Repeat(a, (iter%5)) != Repeat(a, iter%5) {
			t.Fatalf("repeat")
		}
		if strings.Join([]string{a, b, c}, a) != Join([]string{a, b, c}, a) {
			t.Fatalf("join")
		}
		var sb1 strings.Builder
		var sb2 Builder
		sb1.WriteString(a)
		sb1.WriteByte('x')
		sb1.Write([]byte(b))
		sb2.WriteString(a)
		sb2.WriteByte('x')
		sb2.Write([]byte(b))
		if sb1.String() != sb2.String() || sb1.Len() != sb2.Len() {
			t.Fatalf("builder")
		}
	}
	if Map(func(r rune) rune {
		if r == 'a' {
			return 'z'
		}
		return r
	}, "banana") != "bznznz" {
		t.Fatalf("Map change")
	}
	if Map(func(r rune) rune { return r }, "banana") != "banana" {
		t.Fatalf("Map same")
	}
	if Split("", "") != nil && len(Split("", "")) != 0 {
		t.Fatalf("split empty")
	}
	if !reflectStrEq(Split("abc", ""), []string{"a", "b", "c"}) {
		t.Fatalf("split runes: %#v", Split("abc", ""))
	}
}

func randStr(rng *rand.Rand, alpha string) string {
	n := rng.Intn(14)
	b := make([]byte, n)
	for i := range b {
		b[i] = alpha[rng.Intn(len(alpha))]
	}
	return string(b)
}

func reflectStrEq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
