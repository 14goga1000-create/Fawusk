package encode

import (
	"bytes"
	"encoding/base64"
	"math/rand"
	"strings"
	"testing"
)

type b64Codec struct {
	name    string
	encode  func([]byte) string
	appendE func(dst, src []byte) []byte
	decode  func(string) ([]byte, error)
	appendD func(dst []byte, s string) ([]byte, error)
	std     *base64.Encoding
}

var b64Codecs = []b64Codec{
	{"std", Base64Encode, AppendBase64Encode, Base64Decode, AppendBase64Decode, base64.StdEncoding},
	{"rawstd", Base64EncodeRaw, AppendBase64EncodeRaw, Base64DecodeRaw, AppendBase64DecodeRaw, base64.RawStdEncoding},
	{"url", Base64URLEncode, AppendBase64URLEncode, Base64URLDecode, AppendBase64URLDecode, base64.URLEncoding},
	{"rawurl", Base64URLEncodeRaw, AppendBase64URLEncodeRaw, Base64URLDecodeRaw, AppendBase64URLDecodeRaw, base64.RawURLEncoding},
}

func orEmpty(b []byte) []byte {
	if b == nil {
		return []byte{}
	}
	return b
}

func TestBase64RFC4648Vectors(t *testing.T) {
	vectors := []struct {
		plain string
		std   string
		raw   string
	}{
		{"", "", ""},
		{"f", "Zg==", "Zg"},
		{"fo", "Zm8=", "Zm8"},
		{"foo", "Zm9v", "Zm9v"},
		{"foob", "Zm9vYg==", "Zm9vYg"},
		{"fooba", "Zm9vYmE=", "Zm9vYmE"},
		{"foobar", "Zm9vYmFy", "Zm9vYmFy"},
	}
	for _, v := range vectors {
		if got := Base64Encode([]byte(v.plain)); got != v.std {
			t.Errorf("Base64Encode(%q) = %q, want %q", v.plain, got, v.std)
		}
		if got := Base64EncodeRaw([]byte(v.plain)); got != v.raw {
			t.Errorf("Base64EncodeRaw(%q) = %q, want %q", v.plain, got, v.raw)
		}
		if got := Base64URLEncode([]byte(v.plain)); got != v.std {
			t.Errorf("Base64URLEncode(%q) = %q, want %q", v.plain, got, v.std)
		}
		if got := Base64URLEncodeRaw([]byte(v.plain)); got != v.raw {
			t.Errorf("Base64URLEncodeRaw(%q) = %q, want %q", v.plain, got, v.raw)
		}
		if got, err := Base64Decode(v.std); err != nil || string(got) != v.plain {
			t.Errorf("Base64Decode(%q) = (%q, %v), want %q", v.std, got, err, v.plain)
		}
		if got, err := Base64DecodeRaw(v.raw); err != nil || string(got) != v.plain {
			t.Errorf("Base64DecodeRaw(%q) = (%q, %v), want %q", v.raw, got, err, v.plain)
		}
		if got, err := Base64URLDecode(v.std); err != nil || string(got) != v.plain {
			t.Errorf("Base64URLDecode(%q) = (%q, %v), want %q", v.std, got, err, v.plain)
		}
		if got, err := Base64URLDecodeRaw(v.raw); err != nil || string(got) != v.plain {
			t.Errorf("Base64URLDecodeRaw(%q) = (%q, %v), want %q", v.raw, got, err, v.plain)
		}
	}

	// Alphabet difference: 0xfb 0xff encodes with "+/" in standard and "-_" in URL.
	src := []byte{0xfb, 0xff}
	if got := Base64Encode(src); got != "+/8=" {
		t.Errorf("standard alphabet = %q, want +/8=", got)
	}
	if got := Base64URLEncode(src); got != "-_8=" {
		t.Errorf("URL alphabet = %q, want -_8=", got)
	}
	if got, err := Base64Decode("+/8="); err != nil || !bytes.Equal(got, src) {
		t.Errorf("Base64Decode(+/8=) = (%x, %v)", got, err)
	}
	if got, err := Base64URLDecode("-_8="); err != nil || !bytes.Equal(got, src) {
		t.Errorf("Base64URLDecode(-_8=) = (%x, %v)", got, err)
	}
}

func TestBase64AllByteValues(t *testing.T) {
	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	for _, c := range b64Codecs {
		want := c.std.EncodeToString(all)
		if got := c.encode(all); got != want {
			t.Fatalf("%s encode all bytes = %q, want %q", c.name, got, want)
		}
		got, err := c.decode(want)
		if err != nil || !bytes.Equal(got, all) {
			t.Fatalf("%s decode all bytes = (%x, %v)", c.name, got, err)
		}
	}
}

func TestBase64RandomizedAgainstStdlib(t *testing.T) {
	rng := rand.New(rand.NewSource(0xb64))
	sizes := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 31, 32, 33, 63, 64, 65, 127, 128, 255, 256, 257, 1000, 4096}
	for i := 0; i < 60; i++ {
		sizes = append(sizes, rng.Intn(3000))
	}
	prefix := []byte("keep-me")
	for _, size := range sizes {
		src := make([]byte, size)
		for i := range src {
			src[i] = byte(rng.Intn(256))
		}
		for _, c := range b64Codecs {
			wantEnc := c.std.EncodeToString(src)
			if got := c.encode(src); got != wantEnc {
				t.Fatalf("%s size %d: encode = %q, want %q", c.name, size, got, wantEnc)
			}
			// Append encode must preserve the destination prefix.
			dst := append([]byte(nil), prefix...)
			gotDst := c.appendE(dst, src)
			if !bytes.Equal(gotDst, append(append([]byte(nil), prefix...), wantEnc...)) {
				t.Fatalf("%s size %d: append encode = %q, want prefix + %q", c.name, size, gotDst, wantEnc)
			}
			// Append encode into a zero-length buffer with spare capacity must reuse it.
			backing := make([]byte, 0, len(wantEnc)+8)
			reused := c.appendE(backing, src)
			if !bytes.Equal(reused, []byte(wantEnc)) || &reused[:1][0] != &backing[:1][0] {
				t.Fatalf("%s size %d: append encode did not reuse capacity", c.name, size)
			}

			gotDec, err := c.decode(wantEnc)
			if err != nil || !bytes.Equal(gotDec, src) {
				t.Fatalf("%s size %d: decode = (%x, %v), want %x", c.name, size, gotDec, err, src)
			}
			gotApp, err := c.appendD(append([]byte(nil), prefix...), wantEnc)
			if err != nil || !bytes.Equal(gotApp, append(append([]byte(nil), prefix...), src...)) {
				t.Fatalf("%s size %d: append decode = (%x, %v)", c.name, size, gotApp, err)
			}
			// Capacity reuse for append decode.
			decBacking := make([]byte, 0, size+8)
			reusedDec, err := c.appendD(decBacking, wantEnc)
			if err != nil || !bytes.Equal(reusedDec, src) || size > 0 && &reusedDec[:1][0] != &decBacking[:1][0] {
				t.Fatalf("%s size %d: append decode did not reuse capacity (err=%v)", c.name, size, err)
			}
			// Cross-check against the standard library decoder on its own output.
			stdDec, stdErr := c.std.DecodeString(wantEnc)
			if stdErr != nil || !bytes.Equal(stdDec, src) {
				t.Fatalf("%s size %d: stdlib decode failed: %v", c.name, size, stdErr)
			}
			if decoded, err := c.decode(wantEnc); err != nil || !bytes.Equal(decoded, stdDec) {
				t.Fatalf("%s size %d: stdlib cross-check mismatch", c.name, size)
			}
		}
	}
}

func TestBase64Malformed(t *testing.T) {
	type badCase struct {
		codec   string
		input   string
		wantPos int
	}
	byName := func(name string) b64Codec {
		for _, c := range b64Codecs {
			if c.name == name {
				return c
			}
		}
		t.Fatalf("unknown codec %q", name)
		return b64Codec{}
	}
	cases := []badCase{
		{"std", "A", 0},
		{"std", "Zg", 0},
		{"std", "Zg=", 0},
		{"std", "Zg===", 4},
		{"std", "====", 0},
		{"std", "A===", 1},
		{"std", "AA=A", 3},
		{"std", "AA==AAAA", 2},
		{"std", "Zm9v\n", 4},
		{"std", "Zg== ", 4},
		{"std", "Zm9v!", 4},
		{"std", "Zh==", 1},
		{"std", "Zm9=", 2},
		{"std", "Z===", 1},
		{"std", "Zm9vYg=", 4},
		{"std", "-_8=", 0},
		{"std", "Zm9v\x00", 4},
		{"rawstd", "A", 0},
		{"rawstd", "Zh", 1},
		{"rawstd", "Zg=", 2},
		{"rawstd", "Zg==", 2},
		{"rawstd", "Zm9", 2},
		{"rawstd", "Zm9v!", 4},
		{"rawstd", "Zm9v\n", 4},
		{"rawstd", "-_8", 0},
		{"url", "A", 0},
		{"url", "Zg", 0},
		{"url", "====", 0},
		{"url", "AA=A", 3},
		{"url", "Zh==", 1},
		{"url", "+/8=", 0},
		{"rawurl", "A", 0},
		{"rawurl", "Zh", 1},
		{"rawurl", "Zg=", 2},
		{"rawurl", "+/8", 0},
	}
	for _, tc := range cases {
		c := byName(tc.codec)
		got, err := c.decode(tc.input)
		if err == nil {
			t.Errorf("%s decode(%q) = %x, want error", tc.codec, tc.input, got)
			continue
		}
		de, ok := err.(*DecodeError)
		if !ok {
			t.Errorf("%s decode(%q): error type %T, want *DecodeError", tc.codec, tc.input, err)
			continue
		}
		if de.Pos != tc.wantPos {
			t.Errorf("%s decode(%q): error pos = %d, want %d (%v)", tc.codec, tc.input, de.Pos, tc.wantPos, err)
		}
		if got != nil {
			t.Errorf("%s decode(%q): returned %x alongside error", tc.codec, tc.input, got)
		}
		// Append decode must also return nil on error.
		if got, err := c.appendD([]byte("prefix"), tc.input); err == nil || got != nil {
			t.Errorf("%s append decode(%q) = (%x, %v), want (nil, error)", tc.codec, tc.input, got, err)
		}
	}

	// Accepted edge cases: empty input and canonical padding.
	for _, c := range b64Codecs {
		if got, err := c.decode(""); err != nil || len(got) != 0 {
			t.Errorf("%s decode(empty) = (%x, %v)", c.name, got, err)
		}
	}
	if got, err := Base64Decode("AA=="); err != nil || !bytes.Equal(got, []byte{0}) {
		t.Errorf("Base64Decode(AA==) = (%x, %v)", got, err)
	}
	if got, err := Base64Decode("AAA="); err != nil || !bytes.Equal(got, []byte{0, 0}) {
		t.Errorf("Base64Decode(AAA=) = (%x, %v)", got, err)
	}
	if got, err := Base64URLDecodeRaw("-_8"); err != nil || !bytes.Equal(got, []byte{0xfb, 0xff}) {
		t.Errorf("Base64URLDecodeRaw(-_8) = (%x, %v)", got, err)
	}
}

func TestBase64MalformedRandomNoPanic(t *testing.T) {
	rng := rand.New(rand.NewSource(0xbadb64))
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/-_= \r\n\t!@"
	for i := 0; i < 5000; i++ {
		n := rng.Intn(40)
		var sb strings.Builder
		for j := 0; j < n; j++ {
			sb.WriteByte(alphabet[rng.Intn(len(alphabet))])
		}
		in := sb.String()
		for _, c := range b64Codecs {
			got, err := c.decode(in)
			if err != nil {
				de, ok := err.(*DecodeError)
				if !ok {
					t.Fatalf("%s decode(%q): error type %T", c.name, in, err)
				}
				if de.Pos < 0 || de.Pos > len(in) {
					t.Fatalf("%s decode(%q): error pos %d out of range", c.name, in, de.Pos)
				}
				if got != nil {
					t.Fatalf("%s decode(%q): non-nil result with error", c.name, in)
				}
				continue
			}
			// Any accepted input must round-trip canonically.
			if re := c.encode(got); re != in {
				t.Fatalf("%s decode(%q) accepted non-canonical input: re-encoded as %q", c.name, in, re)
			}
		}
	}
}

func TestBase64LargeInput(t *testing.T) {
	rng := rand.New(rand.NewSource(0x1a26e))
	src := make([]byte, 1<<20+3)
	for i := range src {
		src[i] = byte(rng.Intn(256))
	}
	for _, c := range b64Codecs {
		enc := c.encode(src)
		if enc != c.std.EncodeToString(src) {
			t.Fatalf("%s: large encode mismatch", c.name)
		}
		dec, err := c.decode(enc)
		if err != nil || !bytes.Equal(dec, src) {
			t.Fatalf("%s: large decode mismatch (err=%v)", c.name, err)
		}
	}
}

func TestDecodeErrorString(t *testing.T) {
	e := &DecodeError{Pos: 42, Msg: "base64: invalid character"}
	if got := e.Error(); got != "base64: invalid character at byte 42" {
		t.Fatalf("Error() = %q", got)
	}
	for _, tc := range []struct {
		v    int
		want string
	}{{0, "0"}, {7, "7"}, {10, "10"}, {-1, "-1"}, {-12345, "-12345"}, {1 << 30, "1073741824"}} {
		if got := itoa(tc.v); got != tc.want {
			t.Errorf("itoa(%d) = %q, want %q", tc.v, got, tc.want)
		}
	}
}
