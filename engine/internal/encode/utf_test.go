package encode

import (
	"bytes"
	"encoding/binary"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func TestUTF8ValidAndCountVectors(t *testing.T) {
	valid := []string{
		"",
		"hello, world",
		"Привет, мир",
		"こんにちは",
		"😀🚀",
		"\u0000\u007f\u0080\u07ff\u0800\uffff",
		"\U00010000\U0010FFFF",
		"\uFFFD",
	}
	for _, s := range valid {
		b := []byte(s)
		if !ValidUTF8(b) {
			t.Errorf("ValidUTF8(%q) = false, want true", s)
		}
		if got, want := UTF8RuneCount(b), utf8.RuneCount(b); got != want {
			t.Errorf("UTF8RuneCount(%q) = %d, want %d", s, got, want)
		}
	}
	invalid := [][]byte{
		{0x80},
		{0xbf},
		{0xc0, 0x80},             // overlong NUL
		{0xc1, 0xbf},             // overlong
		{0xc2},                   // truncated 2-byte
		{0xc2, 0x20},             // bad continuation
		{0xe0, 0x80, 0x80},       // overlong 3-byte
		{0xe0, 0x9f, 0xbf},       // overlong 3-byte
		{0xe2, 0x82},             // truncated 3-byte
		{0xe2, 0x28, 0xa1},       // bad continuation
		{0xed, 0xa0, 0x80},       // UTF-16 high surrogate
		{0xed, 0xbf, 0xbf},       // UTF-16 low surrogate
		{0xf0, 0x80, 0x80, 0x80}, // overlong 4-byte
		{0xf0, 0x8f, 0xbf, 0xbf}, // overlong 4-byte
		{0xf4, 0x90, 0x80, 0x80}, // above U+10FFFF
		{0xf5, 0x80, 0x80, 0x80}, // invalid lead
		{0xf8, 0x88, 0x80, 0x80, 0x80},
		{0xfe},
		{0xff},
		{0xf0, 0x9f, 0x98},       // truncated 4-byte
		{0xf0, 0x9f, 0x41, 0x80}, // bad continuation
		[]byte("ok\xffbad"),
		[]byte("\xe2\x82\xac\xe2\x82"),
	}
	for _, b := range invalid {
		if ValidUTF8(b) {
			t.Errorf("ValidUTF8(% x) = true, want false", b)
		}
		if utf8.Valid(b) {
			t.Fatalf("test bug: stdlib considers % x valid", b)
		}
		if got, want := UTF8RuneCount(b), utf8.RuneCount(b); got != want {
			t.Errorf("UTF8RuneCount(% x) = %d, want %d", b, got, want)
		}
	}
	if r, n := UTF8DecodeRune(nil); r != utf8.RuneError || n != 0 {
		t.Errorf("UTF8DecodeRune(nil) = (%U, %d), want (U+FFFD, 0)", r, n)
	}
}

// checkUTF8Decode compares our decoder against unicode/utf8 across every byte
// offset of b, including invalid and truncated sequences.
func checkUTF8Decode(t *testing.T, b []byte) {
	t.Helper()
	for i := 0; i < len(b); {
		wantR, wantN := utf8.DecodeRune(b[i:])
		gotR, gotN := UTF8DecodeRune(b[i:])
		if gotR != wantR || gotN != wantN {
			t.Fatalf("UTF8DecodeRune(% x @%d) = (%U, %d), stdlib = (%U, %d)", b, i, gotR, gotN, wantR, wantN)
		}
		if gotN < 1 {
			t.Fatalf("UTF8DecodeRune(% x @%d) made no progress", b, i)
		}
		i += gotN
	}
	if ValidUTF8(b) != utf8.Valid(b) {
		t.Fatalf("ValidUTF8(% x) = %v, stdlib = %v", b, ValidUTF8(b), utf8.Valid(b))
	}
	if got, want := UTF8RuneCount(b), utf8.RuneCount(b); got != want {
		t.Fatalf("UTF8RuneCount(% x) = %d, stdlib = %d", b, got, want)
	}
}

func TestUTF8RandomizedAgainstStdlib(t *testing.T) {
	rng := rand.New(rand.NewSource(0x8f8))
	for i := 0; i < 4000; i++ {
		n := rng.Intn(48)
		b := make([]byte, n)
		mode := rng.Intn(4)
		for j := range b {
			switch mode {
			case 0:
				b[j] = byte(rng.Intn(256))
			case 1:
				// Concentrate on multi-byte lead/continuation bytes.
				choices := []byte{0x00, 0x41, 0x7f, 0x80, 0xbf, 0xc0, 0xc1, 0xc2, 0xdf, 0xe0, 0xed, 0xef, 0xf0, 0xf4, 0xf5, 0xff}
				b[j] = choices[rng.Intn(len(choices))]
			case 2:
				// Valid runes, sometimes concatenated with stray bytes.
				r := randomRune(rng)
				buf := make([]byte, utf8.RuneLen(r))
				utf8.EncodeRune(buf, r)
				copy(b[j:], buf)
				if len(buf) > 0 {
					j += len(buf) - 1
				}
			default:
				b[j] = byte(rng.Intn(0x80))
			}
		}
		checkUTF8Decode(t, b)
	}
}

func randomRune(rng *rand.Rand) rune {
	switch rng.Intn(6) {
	case 0:
		return rune(rng.Intn(0x80))
	case 1:
		return rune(0x80 + rng.Intn(0x800-0x80))
	case 2:
		return rune(0x800 + rng.Intn(0xD800-0x800))
	case 3:
		return rune(0xE000 + rng.Intn(0x10000-0xE000))
	case 4:
		return rune(0x10000 + rng.Intn(0x110000-0x10000))
	default:
		// Interesting boundaries.
		edges := []rune{0, 0x7f, 0x80, 0x7ff, 0x800, 0xd7ff, 0xe000, 0xffff, 0x10000, 0x10ffff, 0xfffd}
		return edges[rng.Intn(len(edges))]
	}
}

func stdUTF16LE(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[2*i:], u)
	}
	return out
}

func randomString(rng *rand.Rand, n int) string {
	var sb strings.Builder
	for i := 0; i < n; i++ {
		sb.WriteRune(randomRune(rng))
	}
	return sb.String()
}

func TestUTF16LEVectors(t *testing.T) {
	cases := []struct {
		s   string
		hex string
	}{
		{"", ""},
		{"A", "4100"},
		{"AB", "41004200"},
		{"Привет", "1f0440043804320435044204"},
		{"€", "ac20"},
		{"😀", "3dd800de"},
		{"\U0010FFFF", "ffdbffdf"},
		{"\uFEFF", "fffe"},
		{"a€😀", "6100ac203dd800de"},
		{"\x00", "0000"},
	}
	for _, tc := range cases {
		var want []byte
		for i := 0; i+1 < len(tc.hex); i += 2 {
			hi := hexNibble(tc.hex[i])
			lo := hexNibble(tc.hex[i+1])
			want = append(want, byte(hi<<4|lo))
		}
		if tc.hex == "" {
			want = []byte{}
		}
		got := UTF16LEEncode(tc.s)
		if !bytes.Equal(got, want) {
			t.Errorf("UTF16LEEncode(%q) = % x, want % x", tc.s, got, want)
		}
		if !bytes.Equal(got, stdUTF16LE(tc.s)) {
			t.Errorf("UTF16LEEncode(%q) = % x differs from stdlib % x", tc.s, got, stdUTF16LE(tc.s))
		}
		dec, err := UTF16LEDecode(want)
		if err != nil || dec != tc.s {
			t.Errorf("UTF16LEDecode(% x) = (%q, %v), want %q", want, dec, err, tc.s)
		}
	}
}

func TestUTF16LERandomizedAgainstStdlib(t *testing.T) {
	rng := rand.New(rand.NewSource(0x16e))
	// Valid strings.
	for i := 0; i < 1500; i++ {
		s := randomString(rng, rng.Intn(40))
		want := stdUTF16LE(s)
		got := UTF16LEEncode(s)
		if !bytes.Equal(got, want) {
			t.Fatalf("UTF16LEEncode(%q) = % x, stdlib = % x", s, got, want)
		}
		if len(got)%2 != 0 {
			t.Fatalf("UTF16LEEncode(%q) returned odd length %d", s, len(got))
		}
		// Decode via our strict decoder.
		dec, err := UTF16LEDecode(got)
		if err != nil || dec != s {
			t.Fatalf("UTF16LEDecode(encode(%q)) = (%q, %v)", s, dec, err)
		}
		// Cross-check against unicode/utf16.Decode.
		units := make([]uint16, len(got)/2)
		for j := range units {
			units[j] = binary.LittleEndian.Uint16(got[2*j:])
		}
		if std := string(utf16.Decode(units)); std != s {
			t.Fatalf("stdlib utf16.Decode round trip failed for %q: got %q", s, std)
		}
	}
	// Arbitrary byte strings (often invalid UTF-8): replacement behaviour must
	// match utf16.Encode([]rune(s)) exactly.
	for i := 0; i < 1500; i++ {
		n := rng.Intn(48)
		raw := make([]byte, n)
		for j := range raw {
			if rng.Intn(3) == 0 {
				choices := []byte{0x41, 0x80, 0xbf, 0xc0, 0xc2, 0xe0, 0xed, 0xf0, 0xf4, 0xff}
				raw[j] = choices[rng.Intn(len(choices))]
			} else {
				raw[j] = byte(rng.Intn(256))
			}
		}
		s := string(raw)
		if got, want := UTF16LEEncode(s), stdUTF16LE(s); !bytes.Equal(got, want) {
			t.Fatalf("UTF16LEEncode(raw % x) = % x, stdlib = % x", raw, got, want)
		}
	}
}

func TestUTF16LEMalformed(t *testing.T) {
	cases := []struct {
		name    string
		in      []byte
		wantPos int
	}{
		{"odd-1", []byte{0x00}, 0},
		{"odd-3", []byte{0x41, 0x00, 0x42}, 2},
		{"lone-high", []byte{0x00, 0xD8}, 0},
		{"truncated-pair", []byte{0x3D, 0xD8}, 0},
		{"high-then-ascii", []byte{0x00, 0xD8, 0x41, 0x00}, 0},
		{"high-then-high", []byte{0x00, 0xD8, 0x00, 0xD8, 0x00, 0xDC}, 0},
		{"lone-low", []byte{0x00, 0xDC}, 0},
		{"low-then-high", []byte{0x00, 0xDC, 0x00, 0xD8}, 0},
		{"valid-then-lone-low", []byte{0x3D, 0xD8, 0x00, 0xDE, 0x41, 0x00, 0x00, 0xDC}, 6},
		{"valid-then-high", []byte{0x3D, 0xD8, 0x00, 0xDE, 0x00, 0xD8, 0x41, 0x00}, 4},
		{"max-high-at-end", []byte{0xFF, 0xDB}, 0},
		{"odd-after-valid", []byte{0x41, 0x00, 0x42}, 2},
	}
	for _, tc := range cases {
		got, err := UTF16LEDecode(tc.in)
		if err == nil {
			t.Errorf("%s: UTF16LEDecode(% x) = %q, want error", tc.name, tc.in, got)
			continue
		}
		de, ok := err.(*DecodeError)
		if !ok {
			t.Errorf("%s: error type %T, want *DecodeError", tc.name, err)
			continue
		}
		if de.Pos != tc.wantPos {
			t.Errorf("%s: error pos = %d, want %d (%v)", tc.name, de.Pos, tc.wantPos, err)
		}
		if got != "" {
			t.Errorf("%s: error result = %q, want empty", tc.name, got)
		}
	}
	if got, err := UTF16LEDecode(nil); err != nil || got != "" {
		t.Errorf("UTF16LEDecode(nil) = (%q, %v)", got, err)
	}
}

func TestUTF16LEDecodeRandomNoPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(0x1616))
	for i := 0; i < 6000; i++ {
		n := rng.Intn(40)
		b := make([]byte, n)
		for j := range b {
			b[j] = byte(rng.Intn(256))
		}
		s, err := UTF16LEDecode(b)
		if err != nil {
			de, ok := err.(*DecodeError)
			if !ok {
				t.Fatalf("UTF16LEDecode(% x): error type %T", b, err)
			}
			if de.Pos < 0 || de.Pos > len(b) {
				t.Fatalf("UTF16LEDecode(% x): error pos %d out of range", b, de.Pos)
			}
			continue
		}
		if !ValidUTF8([]byte(s)) {
			t.Fatalf("UTF16LEDecode(% x) produced invalid UTF-8 % x", b, s)
		}
		if !bytes.Equal(UTF16LEEncode(s), b) {
			t.Fatalf("UTF16LEDecode(% x) accepted input that does not re-encode identically (% x)", b, UTF16LEEncode(s))
		}
	}
}
