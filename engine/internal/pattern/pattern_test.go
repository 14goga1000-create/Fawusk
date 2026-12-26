package pattern

import "testing"

func TestVectors(t *testing.T) {
	cases := []struct {
		pat  string
		in   string
		want bool
	}{
		{"", "", true},
		{"", "abc", true},
		{"abc", "xxabcxx", true},
		{"abc", "ab", false},
		{"a.c", "abc", true},
		{"a.c", "a\nc", false},
		{"(?s)a.c", "a\nc", true},
		{"a*", "", true},
		{"b+a+", "baa", true},
		{"^a{2,3}$", "aa", true},
		{"^a{2,3}$", "aaa", true},
		{"^a{2,3}$", "aaaa", false},
		{"^a{2,3}$", "a", false},
		{"a{4}", "xaaaay", true},
		{"^a{2,}$", "a", false},
		{"^a{2,}$", "aaaaa", true},
		{"a{0}", "bbb", true},
		{"(?:ab|cd)+", "xcdabz", true},
		{"^(ab|cd)$", "cd", true},
		{"^a|b$", "b", true},
		{"^a|b$", "xay", false},
		{"^(a|)$", "", true},
		{"^(a|)$", "a", true},
		{"^$", "", true},
		{"^$", "x", false},
		{"^(a|)$", "b", false},
		{"(?i)abc", "AbC", true},
		{"(?i)[a-c]+", "B", true},
		{"(?i)[^a]", "A", false},
		{"(?i)[^a]", "B", true},
		{"(?i:a)b", "Ab", true},
		{"(?i:a)b", "AB", false},
		{"a(?i)b", "aB", true},
		{"(?i)a(?-i)b", "AB", false},
		{"(?i)a(?-i)b", "Ab", true},
		{"(?i:a(?-i)b)", "AB", false},
		{"(?i-s:a)b", "Ab", true},
		{"(?m)^b$", "a\nb\nc", true},
		{"^b$", "a\nb\nc", false},
		{"\\Aabc\\z", "abc", true},
		{"\\Aabc\\z", "xabc", false},
		{"\\bword\\b", "a word!", true},
		{"\\bword\\b", "sword", false},
		{"\\bword\\b", "word_x", false},
		{"\\Bord\\B", "swordfish", true},
		{"\\Bz\\B", "z", false},
		{"\\Bz\\B", "!z!", false},
		{"\\Bz\\B", "azb", true},
		{"\\x41", "A", true},
		{"\\.", "a.b", true},
		{"\\.", "ab", false},
		{"a\\n", "a\nb", true},
		{"[\\x30-\\x39]+", "x42y", true},
		{"[a\\-c]", "-", true},
		{"[a\\-c]", "b", false},
		{"[]a]", "]", true},
		{"[]a]", "b", false},
		{"[^]a]", "b", true},
		{"[^]a]", "]", false},
		{"[a-]", "-", true},
		{"[a-]", "b", false},
		{"[--0]", "/", true},
		{"\\d+", "x123y", true},
		{"\\D", "5", false},
		{"\\D", "5a", true},
		{"\\s", "a b", true},
		{"\\s", "ab", false},
		{"\\w+", "a_1", true},
		{"\\W", "a_b", false},
		{"\\W", "a-b", true},
		{"a|", "", true},
		{"a|", "xyz", true},
		{"a+?", "aaa", true},
		{"a{2,3}?", "aa", true},
		{"(^)*", "abc", true},
		{"(){0,3}x", "x", true},
	}
	for _, tc := range cases {
		re, err := Compile(tc.pat)
		if err != nil {
			t.Fatalf("Compile(%q) error: %v", tc.pat, err)
		}
		if got := re.MatchString(tc.in); got != tc.want {
			t.Fatalf("pattern %q on %q = %v, want %v (states=%d)", tc.pat, tc.in, got, tc.want, re.NumStates())
		}
		if re.String() != tc.pat {
			t.Fatalf("String() = %q, want %q", re.String(), tc.pat)
		}
	}
}

func TestByteOrientedMatching(t *testing.T) {
	re, err := Compile("\\xff")
	if err != nil {
		t.Fatal(err)
	}
	if !re.Match([]byte{0x00, 0xff}) || re.Match([]byte{0x00, 0x01}) {
		t.Fatalf("\\xff byte matching failed")
	}
	re, err = Compile("[^\\x00]")
	if err != nil {
		t.Fatal(err)
	}
	if !re.Match([]byte{0x00, 0xff}) || re.Match([]byte{0x00, 0x00}) {
		t.Fatalf("negated byte class failed")
	}
}

func TestCompileErrors(t *testing.T) {
	bad := []string{
		`(?=a)`,
		`(?!a)`,
		`(?<=a)`,
		`(?<!a)`,
		`(?>a)`,
		`(?P<n>a)`,
		`(?<n>a)`,
		`\1`,
		`\2`,
		`(?i`,
		`(?`,
		`(?x)a`,
		`a**`,
		`a+*`,
		`a{2}{3}`,
		`*a`,
		`+`,
		`?`,
		`[a`,
		`[z-a]`,
		`[]`,
		`[^]`,
		`[a-\d]`,
		`\`,
		`\x1`,
		`\xZZ`,
		`\q`,
		`[\b]`,
		`\b+`,
		`a{1001}`,
		`a{2,1}`,
		`a{1,2000}`,
	}
	for _, pat := range bad {
		if _, err := Compile(pat); err == nil {
			t.Fatalf("Compile(%q) succeeded, want error", pat)
		} else if _, ok := err.(*Error); !ok {
			t.Fatalf("Compile(%q) error is %T, want *Error", pat, err)
		}
	}
}

func TestLimits(t *testing.T) {
	if _, err := Compile(string(makeBytes('a', maxPatternLen+1))); err == nil {
		t.Fatalf("oversized pattern accepted")
	}
	deep := ""
	for i := 0; i < maxGroupDepth+10; i++ {
		deep += "("
	}
	deep += "a"
	for i := 0; i < maxGroupDepth+10; i++ {
		deep += ")"
	}
	if _, err := Compile(deep); err == nil {
		t.Fatalf("deeply nested pattern accepted")
	}
	if _, err := Compile("((a{100}){100}){100}"); err == nil {
		t.Fatalf("explosive repeat accepted")
	}
	if _, err := Compile("a{1000}"); err != nil {
		t.Fatalf("max repeat rejected: %v", err)
	}
	re := MustCompile("^a{0,2}$")
	if !re.MatchString("aa") || re.MatchString("aaa") {
		t.Fatalf("bounded quantifier mismatch")
	}
}

func makeBytes(c byte, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = c
	}
	return b
}
