package bytex

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestParity(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alpha := []byte("abcXYZ012 ,.\r\n\t\x00\xff")
	randBytes := func(max int) []byte {
		n := rng.Intn(max + 1)
		b := make([]byte, n)
		for i := range b {
			b[i] = alpha[rng.Intn(len(alpha))]
		}
		return b
	}
	for i := 0; i < 3000; i++ {
		a, b := randBytes(24), randBytes(5)
		if Contains(a, b) != bytes.Contains(a, b) {
			t.Fatalf("Contains mismatch %q %q", a, b)
		}
		if Count(a, b) != bytes.Count(a, b) {
			t.Fatalf("Count mismatch %q %q", a, b)
		}
		if Equal(a, b) != bytes.Equal(a, b) || HasPrefix(a, b) != bytes.HasPrefix(a, b) {
			t.Fatalf("Equal/HasPrefix mismatch %q %q", a, b)
		}
		if Index(a, b) != bytes.Index(a, b) || IndexByte(a, 'a') != bytes.IndexByte(a, 'a') {
			t.Fatalf("Index mismatch %q %q", a, b)
		}
		if ContainsAny(a, "zZ,") != bytes.ContainsAny(a, "zZ,") {
			t.Fatalf("ContainsAny mismatch %q", a)
		}
		c := randBytes(3)
		if got, want := string(ReplaceAll(a, b, c)), string(bytes.ReplaceAll(a, b, c)); got != want {
			t.Fatalf("ReplaceAll mismatch %q %q %q: %q vs %q", a, b, c, got, want)
		}
	}
	fixed := []string{"Hello World\r\n", "  \tabc \n", "aAbB"}
	for _, s := range fixed {
		b := []byte(s)
		if string(ToLower(b)) != string(bytes.ToLower(b)) || string(ToUpper(b)) != string(bytes.ToUpper(b)) {
			t.Fatalf("case mismatch %q", s)
		}
		if string(TrimSpace(b)) != string(bytes.TrimSpace(b)) || string(TrimLeft(b, " \t")) != string(bytes.TrimLeft(b, " \t")) || string(TrimRight(b, " \t\n")) != string(bytes.TrimRight(b, " \t\n")) {
			t.Fatalf("trim mismatch %q", s)
		}
	}
	var buf Buffer
	buf.WriteString("ab")
	buf.WriteByte('c')
	buf.Write([]byte("def"))
	if buf.String() != "abcdef" || buf.Len() != 6 || !bytes.Equal(buf.Bytes(), []byte("abcdef")) {
		t.Fatalf("buffer mismatch %q", buf.String())
	}
	buf.Reset()
	if buf.Len() != 0 {
		t.Fatalf("reset failed")
	}
}
