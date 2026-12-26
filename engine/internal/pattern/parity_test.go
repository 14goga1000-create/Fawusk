package pattern

import (
	"math/rand"
	"regexp"
	"testing"
)

var parityAtoms = []string{
	"a", "b", "c", "0", "1", "_", " ", "-",
	"[a-c]", "[^a-c0]", "[0-9_]", "[abc-]", "[A-Za-z]",
	`\d`, `\D`, `\w`, `\W`, `\s`, `\S`,
	".", `\.`, `\x41`, `\n`, `[\dA-F]`,
}

var parityAnchors = []string{"^", "$", `\A`, `\z`, `\b`, `\B`}

var parityQuants = []string{
	"", "", "", "*", "+", "?", "{0}", "{1}", "{2}", "{1,3}", "{0,2}", "{2,}",
	"*?", "+?", "??", "{1,2}?",
}

var parityCorpus = []string{
	"", "a", "b", "c", "0", "1", "_", " ", "-", "\n", "\t", "abc", "a\nb", "A\nB\nC",
	"word word_x", "swordfish!", "a-b_c 012", "aaa", "aaaa", "aab", "x", "xy",
	"{a}", "a\tb", "ABCabc", "a\n\nb", "!", "a=b]", "0\n1", "aAbBcC",
}

func randText(r *rand.Rand, n int) string {
	const alpha = "abcABC01 _-\n\t=&[]"
	b := make([]byte, n)
	for i := range b {
		b[i] = alpha[r.Intn(len(alpha))]
	}
	return string(b)
}

func parityQuant(r *rand.Rand) string {
	return parityQuants[r.Intn(len(parityQuants))]
}

func parityAtom(r *rand.Rand, depth int) string {
	if depth > 0 && r.Intn(5) == 0 {
		return "(" + parityGen(r, depth-1) + ")"
	}
	return parityAtoms[r.Intn(len(parityAtoms))]
}

func parityGen(r *rand.Rand, depth int) string {
	if depth <= 0 {
		if r.Intn(3) == 0 {
			return parityAnchors[r.Intn(len(parityAnchors))]
		}
		return parityAtoms[r.Intn(len(parityAtoms))]
	}
	switch r.Intn(12) {
	case 0, 1, 2, 3:
		return parityAtom(r, depth) + parityQuant(r)
	case 4:
		return "(" + parityGen(r, depth-1) + ")" + parityQuant(r)
	case 5:
		return "(?:" + parityGen(r, depth-1) + ")" + parityQuant(r)
	case 6:
		return "(?i:" + parityGen(r, depth-1) + ")" + parityQuant(r)
	case 7:
		return "(?m:" + parityGen(r, depth-1) + ")" + parityQuant(r)
	case 8:
		return "(?s:" + parityGen(r, depth-1) + ")" + parityQuant(r)
	case 9:
		return parityGen(r, depth-1) + parityGen(r, depth-1)
	case 10:
		return parityGen(r, depth-1) + "|" + parityGen(r, depth-1)
	default:
		return "(?m)" + parityGen(r, depth-1)
	}
}

func TestParityWithStdlib(t *testing.T) {
	r := rand.New(rand.NewSource(20261221))
	inputs := append([]string(nil), parityCorpus...)
	for i := 0; i < 24; i++ {
		inputs = append(inputs, randText(r, r.Intn(18)))
	}
	checked := 0
	for i := 0; i < 700; i++ {
		pat := parityGen(r, 3)
		for _, full := range []string{pat, "(?is)" + pat} {
			std, serr := regexp.Compile(full)
			ours, oerr := Compile(full)
			if serr != nil {
				if oerr != nil {
					continue
				}
				t.Fatalf("ours accepted pattern stdlib rejected %q: %v", full, serr)
			}
			if oerr != nil {
				t.Fatalf("ours rejected pattern %q: %v", full, oerr)
			}
			for _, in := range inputs {
				got := ours.MatchString(in)
				want := std.MatchString(in)
				if got != want {
					t.Fatalf("mismatch pattern=%q input=%q ours=%v stdlib=%v states=%d", full, in, got, want, ours.NumStates())
				}
			}
			checked++
		}
	}
	if checked < 1000 {
		t.Fatalf("too few parity patterns checked: %d", checked)
	}
}

func TestParityExplicit(t *testing.T) {
	patterns := []string{
		`^a$`, `(?m)^a$`, `a$`, `(?m)a$`, `(?s).*`, `.*`, `(?i)[^a-z]`, `[^\]a]`,
		`\bfoo\b`, `\Bfoo`, `foo\B`, `a(?i)b`, `(?i)a(?-i)b`, `(a|b){2,3}`,
		`^$`, `(?m)^$`, `\A\z`, `^a{0}$`, `(?:ab)*c`, `a+?b`, `(a*)*b`,
	}
	inputs := []string{"", "a", "A", "a\n", "\na", "x\na\ny", "foo", " foo ", "foofoo", "abababc", "bbb", "Ab", "AB", "\x00a"}
	for _, pat := range patterns {
		std, serr := regexp.Compile(pat)
		if serr != nil {
			t.Fatalf("stdlib rejected %q: %v", pat, serr)
		}
		ours, err := Compile(pat)
		if err != nil {
			t.Fatalf("Compile(%q): %v", pat, err)
		}
		for _, in := range inputs {
			if ours.MatchString(in) != std.MatchString(in) {
				t.Fatalf("mismatch pattern=%q input=%q ours=%v std=%v", pat, in, ours.MatchString(in), std.MatchString(in))
			}
		}
	}
}
