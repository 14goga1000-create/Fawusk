package pattern

import (
	"regexp"
	"testing"
)

func asciiOnly(b []byte) bool {
	for _, c := range b {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

func FuzzCompileMatch(f *testing.F) {
	seeds := []struct {
		pat  string
		data []byte
	}{
		{"(?is)danger[0-9]+", []byte("DANGER123")},
		{"(?m)^line$", []byte("a\nline\nb")},
		{`\bword\b`, []byte("a word!")},
		{`[a-z]{2,4}x?`, []byte("abcdx")},
		{`^START-ANCHOR`, []byte("START-ANCHOR")},
		{`RX[0-9]{6}END`, []byte("xxRX123456ENDyy")},
		{`(?is)(a|b)*c`, []byte("ABABc")},
		{`(?=foo)`, []byte("foo")},
		{`a{2000}`, []byte("aaa")},
	}
	for _, s := range seeds {
		f.Add(s.pat, s.data)
	}
	f.Fuzz(func(t *testing.T, pat string, data []byte) {
		re, err := Compile(pat)
		if err != nil {
			return
		}
		_ = re.Match(data)
		if len(pat) > 128 || !asciiOnly(data) || !asciiOnly([]byte(pat)) {
			return
		}
		std, serr := regexp.Compile(pat)
		if serr != nil {
			return
		}
		got := re.Match(data)
		want := std.Match(data)
		if got != want {
			t.Fatalf("parity mismatch pat=%q data=%q ours=%v std=%v", pat, data, got, want)
		}
	})
}
