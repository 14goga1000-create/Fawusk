package json

import (
	"bytes"
	stdjson "encoding/json"
	"math"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

// toInterface converts a Value to the Go interface tree produced by decoding
// JSON into interface{} with json.Decoder.UseNumber. Duplicate object keys
// collapse to the last occurrence, like map assignment in stdlib decoding.
func toInterface(v Value) interface{} {
	switch v.Kind {
	case Null:
		return nil
	case Bool:
		return v.Bool
	case Number:
		return stdjson.Number(v.Num)
	case String:
		return v.Str
	case Array:
		out := make([]interface{}, len(v.Arr))
		for i := range v.Arr {
			out[i] = toInterface(v.Arr[i])
		}
		return out
	case Object:
		out := make(map[string]interface{}, len(v.Obj))
		for i := range v.Obj {
			out[v.Obj[i].Key] = toInterface(v.Obj[i].Val)
		}
		return out
	default:
		return nil
	}
}

func stdlibDecode(data []byte) (interface{}, error) {
	dec := stdjson.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v interface{}
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	// Reject trailing tokens, matching Parse's single-value contract.
	var extra interface{}
	if err := dec.Decode(&extra); err == nil {
		return nil, &stdlibTrailingError{}
	}
	return v, nil
}

type stdlibTrailingError struct{}

func (*stdlibTrailingError) Error() string { return "trailing data" }

func TestParseParityWithStdlib(t *testing.T) {
	corpus := []string{
		`null`, `true`, `false`,
		`0`, `-0`, `123`, `-123.456e+7`, `1E-2`, `1e0`, `1e+10`, `-0.0`,
		`123456789012345678901234567890`, `5e-324`, `1.7976931348623157e308`,
		`""`, `"hello"`, `"\""`, `"\\\/\b\f\n\r\t"`,
		`"\u0000\u001f\u007f"`, `"é€😀"`, `"\u00e9\u20ac\ud83d\ude00"`,
		`"\ud83d\ude00"`, `"Привет мир"`, `"line\nbreak"`, `"<>&"`, `"\u2028\u2029"`,
		`[]`, `{}`, ` [ 1 , 2 , 3 ] `, `{"a":1}`, ` { "a" : 1 } `,
		"\t\r\n [1]\n",
		`[null,true,false,0,-1,1.5,1e10,"x",[],{}]`,
		`{"name":"engine","version":1,"tags":["json","stdlib-free"],"nested":{"ok":true,"pi":3.141592653589793,"nil":null}}`,
		`{"arr":[{"a":1},{"b":[2,3,{"c":"d"}]}],"empty":{}}`,
		`[[[[[[[[[[0]]]]]]]]]]`,
		`{"n":-0.000000000000000000000000000001,"big":1e308,"small":1e-308}`,
		`[ 1.0 , 1e2 , -3.5E-4 , 0.0001 ]`,
		`"a\/b"`, `"\\"`, `"\u0041\u0042\u0043"`,
		`{"emoji":"😀😃😄","cyrillic":"Привет","escaped":"\u041F\u0440\u0438\u0432\u0435\u0442"}`,
	}
	for _, doc := range corpus {
		wantStd, err := stdlibDecode([]byte(doc))
		if err != nil {
			t.Fatalf("stdlib decode of %q failed: %v", doc, err)
		}
		v, err := Parse([]byte(doc))
		if err != nil {
			t.Fatalf("Parse(%q) failed: %v", doc, err)
		}
		if got := toInterface(v); !reflect.DeepEqual(got, wantStd) {
			t.Errorf("Parse(%q) -> %#v, want %#v", doc, got, wantStd)
		}
		enc, err := Encode(v)
		if err != nil {
			t.Fatalf("Encode(Parse(%q)) failed: %v", doc, err)
		}
		if !stdjson.Valid(enc) {
			t.Errorf("Encode(Parse(%q)) = %q, not valid JSON per stdlib", doc, enc)
		}
		if !utf8.Valid(enc) {
			t.Errorf("Encode(Parse(%q)) = %q, not valid UTF-8", doc, enc)
		}
		gotStd, err := stdlibDecode(enc)
		if err != nil {
			t.Fatalf("stdlib decode of our encoding %q (from %q) failed: %v", enc, doc, err)
		}
		if !reflect.DeepEqual(gotStd, wantStd) {
			t.Errorf("our encoding %q decodes to %#v, want %#v", enc, gotStd, wantStd)
		}
		reparsed, err := Parse(enc)
		if err != nil {
			t.Fatalf("reparse of %q failed: %v", enc, err)
		}
		if !Equal(v, reparsed) {
			t.Errorf("roundtrip mismatch for %q: %+v vs %+v", doc, v, reparsed)
		}
	}
}

func TestParseErrorsWithOffsets(t *testing.T) {
	cases := []struct {
		in     string
		offset int
	}{
		{"", 0},
		{"   ", 3},
		{"\t\n", 2},
		{"tru", 3},
		{"trux", 3},
		{"true x", 5},
		{"nul", 3},
		{"falsehood", 5},
		{"nulll", 4},
		{"[1 2]", 3},
		{"[1,]", 3},
		{"[,1]", 1},
		{"[1]]", 3},
		{"[1", 2},
		{"[", 1},
		{"{", 1},
		{`{"a"}`, 4},
		{`{"a":}`, 5},
		{`{"a":1,}`, 7},
		{`{"a":1 "b":2}`, 7},
		{`{a:1}`, 1},
		{`{"a":1`, 6},
		{`{"a" 1}`, 5},
		{`{1:2}`, 1},
		{`{"a" "b"}`, 5},
		{`"abc`, 0},
		{`"abc\`, 5},
		{`"\x"`, 1},
		{`"\u12"`, 6},
		{`"\u12G4"`, 5},
		{`"\uD800"`, 1},
		{`"\uD800\u0041"`, 1},
		{`"\uD800x"`, 1},
		{`"\uDC00"`, 1},
		{"\"a\nb\"", 2},
		{"\"\x00\"", 1},
		{"\xef\xbb\xbf{}", 0}, // UTF-8 BOM is not whitespace
		{"01", 1},
		{"-01", 2},
		{"-", 1},
		{"-.5", 1},
		{".5", 0},
		{"1.", 2},
		{"1e", 2},
		{"1e+", 3},
		{"1e-", 3},
		{"+1", 0},
		{"0x10", 1},
		{"1e++2", 3},
		{"00", 1},
		{"NaN", 0},
		{"Infinity", 0},
		{"-Infinity", 1},
		{"1.2.3", 3},
		{"[01]", 2},
		{`{"a":1}x`, 7},
		{"\"\t\"", 1},
		{"null\x00", 4},
		{"/* c */ 1", 0},
	}
	for _, tc := range cases {
		v, err := Parse([]byte(tc.in))
		if err == nil {
			t.Errorf("Parse(%q) succeeded with %+v, want error", tc.in, v)
			continue
		}
		se, ok := err.(*SyntaxError)
		if !ok {
			t.Errorf("Parse(%q) error type %T, want *SyntaxError", tc.in, err)
			continue
		}
		if se.Offset != tc.offset {
			t.Errorf("Parse(%q) error offset = %d (%v), want %d", tc.in, se.Offset, err, tc.offset)
		}
		if !strings.Contains(err.Error(), "at byte "+itoa(tc.offset)) {
			t.Errorf("Parse(%q) error text %q lacks offset", tc.in, err.Error())
		}
	}
	// Unicode escape oddities that need byte-level checks past the table.
	for _, tc := range []struct {
		name string
		in   []byte
	}{
		{"raw invalid byte", []byte{'"', 0xff, '"'}},
		{"overlong", []byte{'"', 0xc0, 0x80, '"'}},
		{"utf8 surrogate", []byte{'"', 0xed, 0xa0, 0x80, '"'}},
		{"truncated multibyte", []byte{'"', 0xe2, 0x82, '"'}},
		{"bad continuation", []byte{'"', 0xe2, '(', 0xa1, '"'}},
		{"above max rune", []byte{'"', 0xf4, 0x90, 0x80, 0x80, '"'}},
		{"lone continuation", []byte{'"', 0x80, '"'}},
		{"truncated at end", []byte{'"', 0xf0, 0x9f, 0x98}},
	} {
		if _, err := Parse(tc.in); err == nil {
			t.Errorf("%s: Parse(% x) succeeded, want error", tc.name, tc.in)
		} else if _, ok := err.(*SyntaxError); !ok {
			t.Errorf("%s: error type %T, want *SyntaxError", tc.name, err)
		}
	}
}

func TestSurrogateAndUTF8Strictness(t *testing.T) {
	// Valid surrogate pair becomes one rune / four UTF-8 bytes.
	v, err := Parse([]byte(`"\uD83D\uDE00"`))
	if err != nil {
		t.Fatalf("Parse surrogate pair: %v", err)
	}
	if s, ok := v.AsString(); !ok || s != "😀" {
		t.Fatalf("surrogate pair decoded to %q, want %q", s, "😀")
	}
	for _, bad := range []string{`"\uD800"`, `"\uDBFF"`, `"\uDC00"`, `"\uDFFF"`, `"\uD800\uD800"`, `"\uD800\u0041"`, `"\uD800\n"`} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("Parse(%s) succeeded, want lone-surrogate error", bad)
		}
	}
	// Embedded NUL from an escape is a normal Go string byte.
	v, err = Parse([]byte(`"\u0000a"`))
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := v.AsString(); s != "\x00a" {
		t.Errorf("escaped NUL = %q", s)
	}
	// Raw valid UTF-8 (including non-characters and U+FFFD) is accepted.
	raw := string([]byte{'"', 0xef, 0xbf, 0xbd, '"'})
	if v, err := Parse([]byte(raw)); err != nil {
		t.Fatalf("raw U+FFFD rejected: %v", err)
	} else if s, _ := v.AsString(); s != "\uFFFD" {
		t.Errorf("raw U+FFFD = %q", s)
	}
}

func nestedArrayJSON(n int) []byte {
	out := make([]byte, 0, 2*n+1)
	for i := 0; i < n; i++ {
		out = append(out, '[')
	}
	out = append(out, '0')
	for i := 0; i < n; i++ {
		out = append(out, ']')
	}
	return out
}

func nestedObjectJSON(n int) []byte {
	out := make([]byte, 0, 5*n+1+n)
	for i := 0; i < n; i++ {
		out = append(out, `{"a":`...)
	}
	out = append(out, '0')
	for i := 0; i < n; i++ {
		out = append(out, '}')
	}
	return out
}

func TestDepthLimit(t *testing.T) {
	// Arrays: 256 nested containers are accepted, the 257th is rejected at
	// its opening bracket.
	if _, err := Parse(nestedArrayJSON(MaxDepth)); err != nil {
		t.Fatalf("Parse(%d nested arrays) failed: %v", MaxDepth, err)
	}
	_, err := Parse(nestedArrayJSON(MaxDepth + 1))
	se, ok := err.(*SyntaxError)
	if !ok || se.Offset != MaxDepth {
		t.Fatalf("Parse(%d nested arrays) error = %v, want *SyntaxError at offset %d", MaxDepth+1, err, MaxDepth)
	}
	if !strings.Contains(err.Error(), "nesting depth") {
		t.Errorf("depth error text = %q", err.Error())
	}
	// Objects behave the same; each level starts with `{"a":` (5 bytes).
	if _, err := Parse(nestedObjectJSON(MaxDepth)); err != nil {
		t.Fatalf("Parse(%d nested objects) failed: %v", MaxDepth, err)
	}
	_, err = Parse(nestedObjectJSON(MaxDepth + 1))
	se, ok = err.(*SyntaxError)
	if !ok || se.Offset != 5*MaxDepth {
		t.Fatalf("Parse(%d nested objects) error = %v, want *SyntaxError at offset %d", MaxDepth+1, err, 5*MaxDepth)
	}
	// Absurd depth must fail fast at the limit, without exhausting the stack.
	if _, err := Parse(nestedArrayJSON(200000)); err == nil {
		t.Fatal("Parse(200000 nested arrays) succeeded")
	} else if se, ok := err.(*SyntaxError); !ok || se.Offset != MaxDepth {
		t.Fatalf("deep array error = %v, want offset %d", err, MaxDepth)
	}
	if _, err := Parse(nestedObjectJSON(200000)); err == nil {
		t.Fatal("Parse(200000 nested objects) succeeded")
	} else if se, ok := err.(*SyntaxError); !ok || se.Offset != 5*MaxDepth {
		t.Fatalf("deep object error = %v, want offset %d", err, 5*MaxDepth)
	}

	// Encode applies the same depth limit (root container is depth 0).
	var v Value = Int(1)
	for i := 0; i < MaxDepth; i++ {
		v = ArrayOf(v)
	}
	enc, err := Encode(v)
	if err != nil {
		t.Fatalf("Encode(%d nested arrays) failed: %v", MaxDepth, err)
	}
	if len(enc) != 2*MaxDepth+1 || enc[0] != '[' || enc[len(enc)-1] != ']' {
		t.Fatalf("Encode(%d nested arrays) produced unexpected %d bytes", MaxDepth, len(enc))
	}
	v = ArrayOf(v)
	if out, err := Encode(v); err == nil {
		t.Fatalf("Encode(%d nested arrays) succeeded (%d bytes), want error", MaxDepth+1, len(out))
	} else if _, ok := err.(*EncodeError); !ok {
		t.Fatalf("Encode depth error type %T, want *EncodeError", err)
	}
	if out, err := AppendEncode([]byte("pre"), v); err == nil || out != nil {
		t.Fatalf("AppendEncode on too-deep value = (%q, %v), want (nil, error)", out, err)
	}
	// The opposite order (array at root plus 255 nested) is also 256 deep.
	var o Value = Int(1)
	for i := 0; i < MaxDepth-1; i++ {
		o = ObjectOf(Member{Key: "k", Val: o})
	}
	o = ArrayOf(o)
	if _, err := Encode(o); err != nil {
		t.Fatalf("Encode(array with %d nested objects) failed: %v", MaxDepth-1, err)
	}
}

func TestInputSizeLimit(t *testing.T) {
	big := make([]byte, MaxInputSize+1)
	_, err := Parse(big)
	se, ok := err.(*SyntaxError)
	if !ok || se.Offset != 0 || !strings.Contains(err.Error(), "maximum size") {
		t.Fatalf("Parse(MaxInputSize+1 bytes) error = %v, want size *SyntaxError", err)
	}
	if MaxInputSize < 1<<20 {
		t.Fatalf("MaxInputSize = %d is unreasonably small", MaxInputSize)
	}
}

func TestParseNumberGrammarAndParity(t *testing.T) {
	valid := []string{
		"0", "-0", "1", "10", "-10", "123456789", "0.0", "-0.0", "0.5", "1.5",
		"1e0", "1E0", "1e+0", "1e-0", "1e10", "1E-10", "123.456e+7", "-123.456e-7",
		"0e0", "0.000", "100.000", "1234567890123456789012345678901234567890",
	}
	for _, lit := range valid {
		v, err := Parse([]byte(lit))
		if err != nil {
			t.Fatalf("Parse(%q) failed: %v", lit, err)
		}
		if v.Kind != Number || v.Num != lit {
			t.Errorf("Parse(%q) = Kind %v Num %q, want Number literal preserved", lit, v.Kind, v.Num)
		}
		enc, err := Encode(v)
		if err != nil || string(enc) != lit {
			t.Errorf("Encode(Parse(%q)) = (%q, %v), want identical literal", lit, enc, err)
		}
		want, err := stdlibDecode([]byte(lit))
		if err != nil {
			t.Fatalf("stdlib decode(%q): %v", lit, err)
		}
		if !reflect.DeepEqual(toInterface(v), want) {
			t.Errorf("Parse(%q) value %#v, stdlib %#v", lit, toInterface(v), want)
		}
	}
	invalid := []string{
		"", "-", "+", "+1", "-+1", "--1", ".", ".5", "-.5", "1.", "1.e2", "-1.",
		"00", "01", "-00", "-01", "1e", "1e+", "1e-", "1E", "1e++1", "1e+-1",
		"0x1", "1_000", "NaN", "Infinity", "-Infinity", "inf", "1,2", "1 2",
		"1..2", "1.2.3", "1ee2", "e1", "0e", "0e+", "١", "１",
	}
	for _, lit := range invalid {
		if _, err := Parse([]byte(lit)); err == nil {
			t.Errorf("Parse(%q) succeeded, want error", lit)
		}
		if validNumberLiteral(lit) {
			t.Errorf("validNumberLiteral(%q) = true, want false", lit)
		}
	}
	for _, lit := range valid {
		if !validNumberLiteral(lit) {
			t.Errorf("validNumberLiteral(%q) = false, want true", lit)
		}
	}
}

func TestIntUintAccessorsAndConstructors(t *testing.T) {
	intCases := []struct {
		lit  string
		want int64
		ok   bool
	}{
		{"0", 0, true},
		{"-0", 0, true},
		{"42", 42, true},
		{"-42", -42, true},
		{"9223372036854775807", math.MaxInt64, true},
		{"-9223372036854775808", math.MinInt64, true},
		{"09223372036854775807", 0, false},
		{"9223372036854775808", 0, false},
		{"-9223372036854775809", 0, false},
		{"99999999999999999999999999999999", 0, false},
		{"1.0", 0, false},
		{"1e3", 0, false},
		{"1E3", 0, false},
		{"+1", 0, false},
		{"", 0, false},
		{"-", 0, false},
		{" 1", 0, false},
		{"1 ", 0, false},
	}
	for _, tc := range intCases {
		got, ok := NumberLiteral(tc.lit).AsInt64()
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("NumberLiteral(%q).AsInt64() = (%d, %v), want (%d, %v)", tc.lit, got, ok, tc.want, tc.ok)
		}
	}
	uintCases := []struct {
		lit  string
		want uint64
		ok   bool
	}{
		{"0", 0, true},
		{"42", 42, true},
		{"18446744073709551615", math.MaxUint64, true},
		{"18446744073709551616", 0, false},
		{"-1", 0, false},
		{"-0", 0, false},
		{"01", 0, false},
		{"1.0", 0, false},
		{"1e3", 0, false},
		{"", 0, false},
		{"-", 0, false},
	}
	for _, tc := range uintCases {
		got, ok := NumberLiteral(tc.lit).AsUint64()
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("NumberLiteral(%q).AsUint64() = (%d, %v), want (%d, %v)", tc.lit, got, ok, tc.want, tc.ok)
		}
	}
	// Wrong kinds.
	for _, v := range []Value{NullValue(), BoolValue(true), StringValue("1"), ArrayOf(), ObjectOf()} {
		if _, ok := v.AsInt64(); ok {
			t.Errorf("%v.AsInt64() succeeded", v.Kind)
		}
		if _, ok := v.AsUint64(); ok {
			t.Errorf("%v.AsUint64() succeeded", v.Kind)
		}
		if v.Kind != Bool {
			if _, ok := v.AsBool(); ok {
				t.Errorf("%v.AsBool() succeeded", v.Kind)
			}
		}
		if v.Kind != String {
			if _, ok := v.AsString(); ok {
				t.Errorf("%v.AsString() succeeded", v.Kind)
			}
		}
	}
	// Integer constructors encode decimal and round-trip.
	ints := []int64{0, 1, -1, 42, -42, math.MaxInt64, math.MinInt64}
	for _, n := range ints {
		var want string
		if n < 0 {
			want = "-" + uint64String(uint64(-n))
		} else {
			want = uint64String(uint64(n))
		}
		enc, err := Encode(Int(n))
		if err != nil || string(enc) != want {
			t.Errorf("Encode(Int(%d)) = (%q, %v), want %q", n, enc, err, want)
		}
		back, ok := Int(n).AsInt64()
		if !ok || back != n {
			t.Errorf("Int(%d).AsInt64() = (%d, %v)", n, back, ok)
		}
		if _, err := Parse(enc); err != nil {
			t.Errorf("Parse(Encode(Int(%d))) failed: %v", n, err)
		}
	}
	for _, n := range []uint64{0, 1, 42, math.MaxUint64} {
		enc, err := Encode(Uint(n))
		if err != nil {
			t.Fatalf("Encode(Uint(%d)): %v", n, err)
		}
		if string(enc) != uint64String(n) {
			t.Errorf("Encode(Uint(%d)) = %q, want %q", n, enc, uint64String(n))
		}
		back, ok := Uint(n).AsUint64()
		if !ok || back != n {
			t.Errorf("Uint(%d).AsUint64() = (%d, %v)", n, back, ok)
		}
	}
}

func TestStringEscaping(t *testing.T) {
	cases := []struct {
		name string
		in   string // raw JSON input
		want string // decoded Go string
		enc  string // expected encoding of decoded string
	}{
		{"plain", `"hello"`, "hello", `"hello"`},
		{"quote backslash slash", `"a\"b\\c\/d"`, `a"b\c/d`, `"a\"b\\c/d"`},
		{"short escapes", `"\b\f\n\r\t"`, "\b\f\n\r\t", `"\b\f\n\r\t"`},
		{"control escapes", `"\u0000\u0001\u001f"`, "\x00\x01\x1f", `"\u0000\u0001\u001f"`},
		{"del stays raw", `"\u007f"`, "\x7f", "\"\x7f\""},
		{"latin and euro raw out", `"\u00e9\u20ac"`, "é€", "\"é€\""},
		{"surrogate pair raw out", `"\ud83d\ude00"`, "😀", "\"😀\""},
		{"html chars raw", `"<>&"`, "<>&", `"<>&"`},
		{"line separators raw", `"\u2028\u2029"`, "\u2028\u2029", "\"\u2028\u2029\""},
		{"solidus literal", `"a/b"`, "a/b", `"a/b"`},
	}
	for _, tc := range cases {
		v, err := Parse([]byte(tc.in))
		if err != nil {
			t.Errorf("%s: Parse(%q) failed: %v", tc.name, tc.in, err)
			continue
		}
		s, ok := v.AsString()
		if !ok || s != tc.want {
			t.Errorf("%s: Parse(%q) = (%q, %v), want %q", tc.name, tc.in, s, ok, tc.want)
			continue
		}
		enc, err := Encode(StringValue(s))
		if err != nil || string(enc) != tc.enc {
			t.Errorf("%s: Encode = (%q, %v), want %q", tc.name, enc, err, tc.enc)
		}
		if q := QuoteString(s); q != tc.enc {
			t.Errorf("%s: QuoteString = %q, want %q", tc.name, q, tc.enc)
		}
		if a := string(AppendQuotedString([]byte("x:"), s)); a != "x:"+tc.enc {
			t.Errorf("%s: AppendQuotedString prefix = %q", tc.name, a)
		}
		// Our output is always accepted by our strict parser and by stdlib.
		re, err := Parse(enc)
		if err != nil {
			t.Errorf("%s: Parse(Encode) failed: %v", tc.name, err)
		} else if rs, _ := re.AsString(); rs != tc.want {
			t.Errorf("%s: roundtrip = %q, want %q", tc.name, rs, tc.want)
		}
		var std string
		if err := stdjson.Unmarshal(enc, &std); err != nil || std != tc.want {
			t.Errorf("%s: stdlib Unmarshal(%q) = (%q, %v), want %q", tc.name, enc, std, err, tc.want)
		}
	}
	// Invalid UTF-8 bytes in Go strings become U+FFFD, one per byte, matching
	// encoding/json's replacement behavior (byte-for-byte with this toolchain).
	invalid := []string{"\xff", "\xff\xfe", "a\xffb", "\xc0\x80", "\xe2\x82", "\xed\xa0\x80", "ok\xf0\x9f\x98"}
	for _, s := range invalid {
		want, err := stdjson.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		got := QuoteString(s)
		if got != string(want) {
			t.Errorf("QuoteString(%q) = %q, want %q (stdlib)", s, got, want)
		}
		enc, err := Encode(StringValue(s))
		if err != nil || string(enc) != string(want) {
			t.Errorf("Encode(StringValue(%q)) = (%q, %v), want %q", s, enc, err, want)
		}
		if !utf8.ValidString(got) {
			t.Errorf("QuoteString(%q) produced invalid UTF-8", s)
		}
	}
}

func TestStringQuoteParityRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(0x57A1A6))
	alphabet := []rune{
		'a', 'Z', '0', ' ', '"', '\\', '/', '\b', '\f', '\n', '\r', '\t',
		0x00, 0x01, 0x1f, 0x7f, 0x80, 0xe9, 0x20ac, 0x1f600,
	}
	for i := 0; i < 3000; i++ {
		n := rng.Intn(20)
		var sb strings.Builder
		for j := 0; j < n; j++ {
			if rng.Intn(5) == 0 {
				sb.WriteByte(byte(rng.Intn(256)))
			} else {
				sb.WriteRune(alphabet[rng.Intn(len(alphabet))])
			}
		}
		s := sb.String()
		ours := QuoteString(s)
		if !utf8.ValidString(ours) {
			t.Fatalf("QuoteString(%q) produced invalid UTF-8", s)
		}
		if out := AppendQuotedString([]byte("p"), s); string(out) != "p"+ours {
			t.Fatalf("AppendQuotedString mismatch for %q", s)
		}
		// Semantic parity: decoding our encoding and stdlib's encoding must
		// produce the same Go string.
		stdBytes, err := stdjson.Marshal(s)
		if err != nil {
			t.Fatalf("stdlib Marshal(%q): %v", s, err)
		}
		var oursBack, stdBack string
		if err := stdjson.Unmarshal([]byte(ours), &oursBack); err != nil {
			t.Fatalf("stdlib Unmarshal(%q) failed: %v", ours, err)
		}
		if err := stdjson.Unmarshal(stdBytes, &stdBack); err != nil {
			t.Fatalf("stdlib Unmarshal(%q) failed: %v", stdBytes, err)
		}
		if oursBack != stdBack {
			t.Fatalf("decoded mismatch for %q: ours %q vs stdlib %q", s, oursBack, stdBack)
		}
		// Byte parity whenever neither HTML/line-separator escaping nor
		// invalid UTF-8 is involved.
		if utf8.ValidString(s) && !strings.ContainsAny(s, "<>&\u2028\u2029") && ours != string(stdBytes) {
			t.Fatalf("QuoteString(%q) = %q, want byte-identical %q", s, ours, stdBytes)
		}
		if re, err := Parse([]byte(ours)); err != nil {
			t.Fatalf("Parse(%q) failed: %v", ours, err)
		} else if got, _ := re.AsString(); got != oursBack {
			t.Fatalf("our roundtrip of %q = %q, want %q", s, got, oursBack)
		}
	}
}

func TestEncodeValues(t *testing.T) {
	cases := []struct {
		name string
		v    Value
		want string
	}{
		{"null", NullValue(), "null"},
		{"true", BoolValue(true), "true"},
		{"false", BoolValue(false), "false"},
		{"zero value", Value{}, "null"},
		{"int", Int(42), "42"},
		{"negative int", Int(-42), "-42"},
		{"int64 min", Int(math.MinInt64), "-9223372036854775808"},
		{"int64 max", Int(math.MaxInt64), "9223372036854775807"},
		{"uint zero", Uint(0), "0"},
		{"uint max", Uint(math.MaxUint64), "18446744073709551615"},
		{"float", Float(1.5), "1.5"},
		{"number literal", NumberLiteral("-0.50e+3"), "-0.50e+3"},
		{"string", StringValue("x"), `"x"`},
		{"empty array", ArrayOf(), "[]"},
		{"array", ArrayOf(Int(1), StringValue("a"), NullValue(), BoolValue(false)), `[1,"a",null,false]`},
		{"empty object", ObjectOf(), "{}"},
		{"object order and duplicates", ObjectOf(Member{"b", Int(1)}, Member{"a", Int(2)}, Member{"b", Int(3)}), `{"b":1,"a":2,"b":3}`},
		{"nested", ObjectOf(Member{"list", ArrayOf(Int(1), ObjectOf(Member{"k", StringValue("v")}))}), `{"list":[1,{"k":"v"}]}`},
	}
	for _, tc := range cases {
		got, err := Encode(tc.v)
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: Encode = (%q, %v), want %q", tc.name, got, err, tc.want)
		}
		app, err := AppendEncode([]byte("pre:"), tc.v)
		if err != nil || string(app) != "pre:"+tc.want {
			t.Errorf("%s: AppendEncode = (%q, %v), want %q", tc.name, app, err, "pre:"+tc.want)
		}
	}
	// AppendEncode reuses the destination buffer when capacity allows.
	buf := make([]byte, 0, 128)
	buf = append(buf, "next="...)
	buf, err := AppendEncode(buf, ArrayOf(Int(1), Int(2)))
	if err != nil || string(buf) != "next=[1,2]" {
		t.Fatalf("AppendEncode reuse = (%q, %v)", buf, err)
	}
	buf = buf[:0]
	buf, err = AppendEncode(buf, BoolValue(true))
	if err != nil || string(buf) != "true" {
		t.Fatalf("AppendEncode reset = (%q, %v)", buf, err)
	}
}

func TestEncodeErrors(t *testing.T) {
	badLiterals := []string{"", " ", "01", "+1", "1.", ".5", "1e", "1e+", " 1", "1 ", "NaN", "Infinity", "0x10", "--1", "1,2", "1\n", "\x001", "1_0"}
	for _, lit := range badLiterals {
		v := NumberLiteral(lit)
		out, err := Encode(v)
		if err == nil {
			t.Errorf("Encode(NumberLiteral(%q)) = %q, want error", lit, out)
			continue
		}
		if _, ok := err.(*EncodeError); !ok {
			t.Errorf("Encode(NumberLiteral(%q)) error type %T, want *EncodeError", lit, err)
		}
		if out != nil {
			t.Errorf("Encode error returned non-nil output %q", out)
		}
		if app, err2 := AppendEncode([]byte("pre"), v); err2 == nil || app != nil {
			t.Errorf("AppendEncode(NumberLiteral(%q)) = (%q, %v), want (nil, error)", lit, app, err2)
		}
	}
	for _, v := range []Value{
		{Kind: Kind(99)},
		ArrayOf(Int(1), Value{Kind: Kind(7)}),
		ObjectOf(Member{"ok", Int(1)}, Member{"bad", Value{Kind: Kind(200)}}),
	} {
		if out, err := Encode(v); err == nil {
			t.Errorf("Encode(invalid kind %d) = %q, want error", v.Kind, out)
		} else if _, ok := err.(*EncodeError); !ok {
			t.Errorf("Encode(invalid kind) error type %T, want *EncodeError", err)
		}
	}
}

func TestAccessorsAndEquality(t *testing.T) {
	doc := `{"s":"text","b":true,"n":-12,"u":42,"o":{"x":1},"a":[1,2],"dup":1,"dup":2,"nil":null}`
	v, err := Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if v.Kind != Object {
		t.Fatalf("Kind = %v, want Object", v.Kind)
	}
	if s, ok := mustGet(t, v, "s").AsString(); !ok || s != "text" {
		t.Errorf("s = (%q, %v)", s, ok)
	}
	if b, ok := mustGet(t, v, "b").AsBool(); !ok || !b {
		t.Errorf("b = (%v, %v)", b, ok)
	}
	if n, ok := mustGet(t, v, "n").AsInt64(); !ok || n != -12 {
		t.Errorf("n = (%d, %v)", n, ok)
	}
	if u, ok := mustGet(t, v, "u").AsUint64(); !ok || u != 42 {
		t.Errorf("u = (%d, %v)", u, ok)
	}
	if _, ok := mustGet(t, v, "u").AsInt64(); !ok {
		t.Error("u.AsInt64 failed")
	}
	if _, ok := mustGet(t, v, "n").AsUint64(); ok {
		t.Error("negative n.AsUint64 succeeded")
	}
	// Get returns the first duplicate member.
	if dup, ok := v.Get("dup"); !ok {
		t.Error("Get(dup) missing")
	} else if n, ok := dup.AsInt64(); !ok || n != 1 {
		t.Errorf("Get(dup) = (%d, %v), want first member 1", n, ok)
	}
	if _, ok := v.Get("missing"); ok {
		t.Error("Get(missing) returned ok")
	}
	if _, ok := mustGet(t, v, "a").Get("x"); ok {
		t.Error("Get on array returned ok")
	}
	// Insertion order is preserved by Parse and Encode.
	enc, err := Encode(v)
	if err != nil {
		t.Fatal(err)
	}
	if string(enc) != doc {
		t.Errorf("Encode(Parse(doc)) = %s, want %s", enc, doc)
	}
	// Keys order affects Equal; duplicates and numeric literal text too.
	a, _ := Parse([]byte(`{"a":1,"b":2}`))
	b, _ := Parse([]byte(`{"b":2,"a":1}`))
	if Equal(a, b) {
		t.Error("Equal ignores object member order")
	}
	c, _ := Parse([]byte(`{"a":1,"b":2}`))
	if !a.Equal(c) {
		t.Error("Equal says identical objects differ")
	}
	if Equal(NumberLiteral("1"), NumberLiteral("1.0")) {
		t.Error("Equal treats numeric literals with different text as equal")
	}
	if !Equal(ArrayOf(Int(1), StringValue("x")), ArrayOf(Int(1), StringValue("x"))) {
		t.Error("Equal says identical arrays differ")
	}
	if Equal(ArrayOf(Int(1)), ArrayOf(Int(1), Int(2))) {
		t.Error("Equal ignores array length")
	}
	if !Equal(NullValue(), Value{}) || !Equal(BoolValue(false), BoolValue(false)) {
		t.Error("Equal on scalar values failed")
	}
	if Equal(BoolValue(true), BoolValue(false)) || Equal(StringValue("a"), StringValue("b")) {
		t.Error("Equal on unequal scalars returned true")
	}
	if Equal(Value{Kind: Kind(50)}, Value{Kind: Kind(50)}) {
		t.Error("Equal on unknown kinds returned true")
	}
	// Kind names.
	names := map[Kind]string{Null: "null", Bool: "bool", Number: "number", String: "string", Array: "array", Object: "object", Kind(200): "invalid"}
	for k, want := range names {
		if got := k.String(); got != want {
			t.Errorf("Kind(%d).String() = %q, want %q", k, got, want)
		}
	}
}

func mustGet(t *testing.T, v Value, key string) Value {
	t.Helper()
	out, ok := v.Get(key)
	if !ok {
		t.Fatalf("Get(%q) missing", key)
	}
	return out
}

func TestConstructorsDoNotAliasInputs(t *testing.T) {
	vals := []Value{Int(1), Int(2)}
	arr := ArrayOf(vals...)
	vals[0] = Int(99)
	if arr.Arr[0].Num != "1" {
		t.Errorf("ArrayOf aliased caller slice: %+v", arr.Arr)
	}
	members := []Member{{Key: "a", Val: Int(1)}}
	obj := ObjectOf(members...)
	members[0] = Member{Key: "z", Val: Int(9)}
	if got, _ := obj.Get("a"); got.Num != "1" {
		t.Errorf("ObjectOf aliased caller slice: %+v", obj.Obj)
	}
	if _, ok := obj.Get("z"); ok {
		t.Errorf("ObjectOf sees caller mutation: %+v", obj.Obj)
	}
	if len(ArrayOf().Arr) != 0 || len(ObjectOf().Obj) != 0 {
		t.Error("empty constructors have non-empty slices")
	}
}

func TestFuzzLikeMutations(t *testing.T) {
	corpus := [][]byte{
		[]byte(`{"a":1,"b":[true,false,null,"x\n\u00e9"],"c":{"d":-1.5e+3}}`),
		[]byte(`[0,-0,1.25e-2,"hello",{"k":"v"},[],{},null,true,false]`),
		[]byte(`"\uD83D\uDE00 escaped \"quote\" and \\ backslash"`),
		[]byte(`{"nested":[[[[[1,2,3]]]]],"s":"Привет € 😀"}`),
		[]byte(`  {"empty":{},"nums":[1e0,2E+1,3e-1,0.0001]}  `),
	}
	interesting := []byte{'"', '\\', '[', ']', '{', '}', ':', ',', '0', '1', '9', '-', '+', '.', 'e', 'E', 't', 'f', 'n', 'u', ' ', '\t', '\n', '\x00', '\xff', 0xc0, 0x80, 0xed, 0xa0, 0xf0, 0x9f}
	rng := rand.New(rand.NewSource(0xF0221E))
	for i := 0; i < 6000; i++ {
		doc := corpus[rng.Intn(len(corpus))]
		mut := make([]byte, len(doc))
		copy(mut, doc)
		switch rng.Intn(6) {
		case 0: // flip a random byte to an interesting value
			if len(mut) > 0 {
				mut[rng.Intn(len(mut))] = interesting[rng.Intn(len(interesting))]
			}
		case 1: // delete a slice
			if len(mut) > 1 {
				a := rng.Intn(len(mut))
				b := a + rng.Intn(len(mut)-a)
				mut = append(mut[:a], mut[b:]...)
			}
		case 2: // insert an interesting byte
			a := rng.Intn(len(mut) + 1)
			mut = append(mut, 0)
			copy(mut[a+1:], mut[a:])
			mut[a] = interesting[rng.Intn(len(interesting))]
		case 3: // truncate
			mut = mut[:rng.Intn(len(mut)+1)]
		case 4: // overwrite a slice with random bytes
			for j := 0; j < 1+rng.Intn(3) && len(mut) > 0; j++ {
				mut[rng.Intn(len(mut))] = byte(rng.Intn(256))
			}
		case 5: // duplicate a slice
			if len(mut) > 0 {
				a := rng.Intn(len(mut))
				b := a + rng.Intn(len(mut)-a)
				part := append([]byte(nil), mut[a:b]...)
				pos := rng.Intn(len(mut) + 1)
				mut = append(mut[:pos], append(part, mut[pos:]...)...)
			}
		}
		checkParsedOrError(t, mut)
	}
	// Pure random byte blobs.
	for i := 0; i < 2000; i++ {
		n := rng.Intn(64)
		buf := make([]byte, n)
		for j := range buf {
			buf[j] = byte(rng.Intn(256))
		}
		checkParsedOrError(t, buf)
	}
}

func checkParsedOrError(t *testing.T, data []byte) {
	t.Helper()
	v, err := Parse(data)
	if err != nil {
		se, ok := err.(*SyntaxError)
		if !ok {
			t.Fatalf("Parse(%q) error type %T, want *SyntaxError", data, err)
		}
		if se.Offset < 0 || se.Offset > len(data) {
			t.Fatalf("Parse(%q) error offset %d out of range [0,%d]", data, se.Offset, len(data))
		}
		if !strings.Contains(err.Error(), "at byte ") {
			t.Fatalf("Parse(%q) error text %q lacks offset", data, err.Error())
		}
		return
	}
	if !stdjson.Valid(data) {
		// Strict parser accepted something stdlib rejects: only possible if the
		// stdlib has a stricter structural rule, which should not happen for
		// RFC 8259 values within our depth limit.
		t.Fatalf("Parse(%q) accepted input that encoding/json.Valid rejects", data)
	}
	enc, err := Encode(v)
	if err != nil {
		t.Fatalf("Encode(Parse(%q)) failed: %v", data, err)
	}
	if !stdjson.Valid(enc) {
		t.Fatalf("Encode(Parse(%q)) = %q, stdlib says invalid", data, enc)
	}
	if !utf8.Valid(enc) {
		t.Fatalf("Encode(Parse(%q)) = %q, invalid UTF-8", data, enc)
	}
	re, err := Parse(enc)
	if err != nil {
		t.Fatalf("Parse(Encode(Parse(%q))) failed: %v", data, err)
	}
	if !Equal(v, re) {
		t.Fatalf("roundtrip mismatch for %q: %+v vs %+v", data, v, re)
	}
}
