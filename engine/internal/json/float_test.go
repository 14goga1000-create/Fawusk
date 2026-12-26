package json

import (
	"encoding/json"
	"math"
	"math/big"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

func TestParseFloatKnown(t *testing.T) {
	cases := []string{
		"0", "-0", "1", "-1", "0.1", "0.2", "0.3", "1.5", "-1.5",
		"3.141592653589793", "2.718281828459045", "1e0", "1E0", "1e+0", "1e-0",
		"100", "1e2", "1e22", "1e23", "1e-22", "1e-23",
		"9007199254740991", "9007199254740992", "9007199254740993",
		"9007199254740992.5", "9007199254740993.5",
		"0.1000000000000000055511151231257827021181583404541015625",
		"0.30000000000000004", "123456789012345678901234567890",
		"0.000000000000000000000000000001", "1e-323", "1e-324", "4.9e-324",
		"4.9406564584124654e-324", "2.4703282292062328e-324", "2.4703282292062327e-324",
		"2.2250738585072014e-308", "2.225073858507201e-308", "2.2250738585072009e-308",
		"1.7976931348623157e308", "1.7976931348623158e308", "1.7976931348623159e308",
		"1e308", "1e-308", "1e309", "1e-400", "-1e-400",
		"0.000000000000000000000000000000000000000000000000000000000001",
		strings.Repeat("9", 30), strings.Repeat("9", 300) + "e-300",
		"1" + strings.Repeat("0", 400) + "e-400",
		"1234567890123456789012345678901234567890e-20",
	}
	for _, in := range cases {
		got, ok := parseFloat(in)
		want, err := strconv.ParseFloat(in, 64)
		if math.IsInf(want, 0) {
			if ok {
				t.Errorf("parseFloat(%q) = %v, ok; want overflow (false)", in, got)
			}
			continue
		}
		if !ok {
			t.Errorf("parseFloat(%q) failed; strconv gives %v (err %v)", in, want, err)
			continue
		}
		if math.Float64bits(got) != math.Float64bits(want) {
			t.Errorf("parseFloat(%q) = %v (%#x), want %v (%#x)", in, got, math.Float64bits(got), want, math.Float64bits(want))
		}
	}
	// Underflow to signed zero reports success with the proper sign.
	for _, tc := range []struct {
		in  string
		neg bool
	}{{"1e-400", false}, {"-1e-400", true}, {"0e999999999", false}, {"-0e-999999999", true}} {
		f, ok := parseFloat(tc.in)
		if !ok || math.Float64bits(f) != math.Float64bits(signedZero(tc.neg)) {
			t.Errorf("parseFloat(%q) = (%v, %v) bits %#x, want signedZero(%v)", tc.in, f, ok, math.Float64bits(f), tc.neg)
		}
	}
	// Huge exponents and malformed literals.
	if _, ok := parseFloat("1e999999999999999999"); ok {
		t.Error("parseFloat accepted overflowing huge exponent")
	}
	if f, ok := parseFloat("0.000000000000000000000000000000000000000000000000000000000001e-999999999999999999"); !ok || f != 0 {
		t.Errorf("tiny value = (%v, %v), want 0", f, ok)
	}
	for _, bad := range []string{"", "-", "+1", ".5", "1.", "01", "-01", "1e", "1e+", "1e-", "NaN", "Inf", "0x10", " 1", "1 ", "1_0"} {
		if f, ok := parseFloat(bad); ok {
			t.Errorf("parseFloat(%q) = %v, ok; want failure", bad, f)
		}
	}
	// Negative zero must be preserved.
	if f, ok := parseFloat("-0"); !ok || math.Float64bits(f) != 1<<63 {
		t.Errorf("parseFloat(-0) = (%v, %v) bits %#x, want -0", f, ok, math.Float64bits(f))
	}
}

func TestParseFloatParityRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(0x5EED))
	// Decimal texts produced by strconv for random finite floats in several formats.
	for i := 0; i < 4000; i++ {
		bits := rng.Uint64()
		if bits>>52&0x7FF == 0x7FF {
			continue // skip NaN/Inf
		}
		f := math.Float64frombits(bits)
		formats := []byte{'g', 'e'}
		if i%4 == 0 {
			formats = append(formats, 'f')
		}
		for _, format := range formats {
			text := strconv.FormatFloat(f, format, -1, 64)
			got, ok := parseFloat(text)
			if !ok {
				t.Fatalf("parseFloat(%q) failed (source float %v, format %c)", text, f, format)
			}
			if math.Float64bits(got) != bits {
				t.Fatalf("parseFloat(%q) = %v (%#x), want %v (%#x)", text, got, math.Float64bits(got), f, bits)
			}
		}
	}
	// Random decimal literals with modest digit counts.
	for i := 0; i < 4000; i++ {
		text := randomDecimalLiteral(rng, 1+rng.Intn(25), rng.Intn(25), rng.Intn(81)-40)
		checkFloatAgainstStrconv(t, text)
	}
	// Long decimal literals that exercise the exact big-integer path,
	// truncation beyond maxSigDigits and sticky rounding.
	for i := 0; i < 1500; i++ {
		nd := 1 + rng.Intn(1200)
		frac := 0
		if rng.Intn(2) == 0 {
			frac = rng.Intn(nd + 1)
			nd += frac
		}
		exp := rng.Intn(80) - 40
		text := randomDecimalLiteral(rng, nd-frac, frac, exp)
		// Force a wide range of resulting orders.
		if i%3 == 0 {
			text = randomOrderedDecimal(rng, 1+rng.Intn(1100), rng.Intn(660)-330)
		}
		checkFloatAgainstStrconv(t, text)
	}
}

func randomDecimalLiteral(rng *rand.Rand, intDigits, fracDigits, exp int) string {
	var sb strings.Builder
	if rng.Intn(2) == 0 {
		sb.WriteByte('-')
	}
	if intDigits < 1 {
		intDigits = 1
	}
	if intDigits == 1 && rng.Intn(3) == 0 {
		sb.WriteByte('0')
	} else {
		sb.WriteByte(byte('1' + rng.Intn(9)))
		for i := 1; i < intDigits; i++ {
			sb.WriteByte(byte('0' + rng.Intn(10)))
		}
	}
	if fracDigits > 0 {
		sb.WriteByte('.')
		for i := 0; i < fracDigits; i++ {
			sb.WriteByte(byte('0' + rng.Intn(10)))
		}
	}
	if exp != 0 {
		sb.WriteByte('e')
		if exp > 0 {
			sb.WriteByte('+')
		}
		sb.WriteString(strconv.Itoa(exp))
	}
	return sb.String()
}

// randomOrderedDecimal builds a number with the requested digit count and
// decimal order (value in [10^(order-1), 10^order)).
func randomOrderedDecimal(rng *rand.Rand, digits, order int) string {
	var sb strings.Builder
	if rng.Intn(2) == 0 {
		sb.WriteByte('-')
	}
	sb.WriteByte(byte('1' + rng.Intn(9)))
	for i := 1; i < digits; i++ {
		sb.WriteByte(byte('0' + rng.Intn(10)))
	}
	sb.WriteByte('e')
	sb.WriteString(strconv.Itoa(order - digits))
	return sb.String()
}

// referenceFloat returns the independently computed float64 value of a JSON
// number literal. Short literals are checked against strconv.ParseFloat. This
// Go toolchain's strconv.ParseFloat mis-handles some literals with more than
// 800 significant digits (for example 918 digits with a negative exponent come
// back off by 10^118), so longer literals are checked against math/big instead.
func referenceFloat(text string) (float64, bool) {
	digits := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == 'e' || c == 'E' {
			break
		}
		if c >= '0' && c <= '9' {
			digits++
		}
	}
	if digits <= maxSigDigits {
		f, _ := strconv.ParseFloat(text, 64)
		return f, true
	}
	bf, ok := new(big.Float).SetPrec(1024).SetString(text)
	if !ok {
		return 0, false
	}
	f, _ := bf.Float64()
	return f, true
}

func checkFloatAgainstStrconv(t *testing.T, text string) {
	t.Helper()
	want, okRef := referenceFloat(text)
	if !okRef {
		t.Fatalf("reference parser rejected %q", text)
	}
	got, ok := parseFloat(text)
	if math.IsInf(want, 0) {
		if ok {
			t.Fatalf("parseFloat(%q) = %v, ok; want overflow error", text, got)
		}
		return
	}
	if !ok {
		t.Fatalf("parseFloat(%q) failed; reference gives %v", text, want)
	}
	if math.Float64bits(got) != math.Float64bits(want) {
		t.Fatalf("parseFloat(%q) = %v (%#x), want %v (%#x)", text, got, math.Float64bits(got), want, math.Float64bits(want))
	}
}

func TestFloatFormatKnown(t *testing.T) {
	vals := []float64{
		0, math.Copysign(0, -1), 1, -1, 0.1, 0.2, 0.3, 1.5, -1.5, 100, -100,
		1e6, 1e20, 1e21, -1e21, 1e-6, 1e-7, 123456789.123, 2.5e-10,
		math.MaxFloat64, -math.MaxFloat64, math.SmallestNonzeroFloat64,
		2.2250738585072014e-308, 2.225073858507201e-308, 1.7976931348623157e308,
		1.0000000000000002, 0.30000000000000004, 9007199254740992,
		math.Pi, math.E, math.Sqrt2,
	}
	for _, f := range vals {
		wantBytes, err := json.Marshal(f)
		if err != nil {
			t.Fatalf("stdlib json.Marshal(%v): %v", f, err)
		}
		want := string(wantBytes)
		got := Float(f).Num
		if got != want {
			t.Errorf("Float(%v).Num = %q, want %q (stdlib encoding/json)", f, got, want)
		}
		if isNonFinite(f) {
			continue
		}
		back, err := strconv.ParseFloat(got, 64)
		if err != nil || math.Float64bits(back) != math.Float64bits(f) {
			t.Errorf("Float(%v) = %q does not round-trip: back=%v err=%v", f, got, back, err)
		}
	}
}

func isNonFinite(f float64) bool {
	return math.IsNaN(f) || math.IsInf(f, 0)
}

func TestFloatFormatParityRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(0xF10A7))
	for i := 0; i < 30000; i++ {
		bits := rng.Uint64()
		if bits>>52&0x7FF == 0x7FF {
			continue
		}
		f := math.Float64frombits(bits)
		wantBytes, err := json.Marshal(f)
		if err != nil {
			t.Fatalf("stdlib Marshal(%v): %v", f, err)
		}
		want := string(wantBytes)
		got := Float(f).Num
		if got != want {
			t.Fatalf("Float(%v [bits %#x]).Num = %q, want %q", f, bits, got, want)
		}
		back, ok := parseFloat(got)
		if !ok || math.Float64bits(back) != bits {
			t.Fatalf("parseFloat(%q) = (%v, %v) bits %#x, want bits %#x", got, back, ok, math.Float64bits(back), bits)
		}
		encoded, err := Encode(Float(f))
		if err != nil || string(encoded) != want {
			t.Fatalf("Encode(Float(%v)) = (%q, %v), want %q", f, encoded, err, want)
		}
	}
}

func TestFloatRoundTripFromLiterals(t *testing.T) {
	rng := rand.New(rand.NewSource(0xD3C1A1))
	for i := 0; i < 3000; i++ {
		var text string
		if i%2 == 0 {
			text = randomDecimalLiteral(rng, 1+rng.Intn(20), rng.Intn(20), rng.Intn(60)-30)
		} else {
			text = randomOrderedDecimal(rng, 1+rng.Intn(40), rng.Intn(640)-320)
		}
		f, ok := parseFloat(text)
		if !ok {
			continue // overflow
		}
		lit := Float(f).Num
		if lit == "" {
			t.Fatalf("Float(%v).Num is empty", f)
		}
		got, ok := parseFloat(lit)
		if !ok || math.Float64bits(got) != math.Float64bits(f) {
			t.Fatalf("literal %q -> %v -> %q -> %v (ok=%v), bits mismatch", text, f, lit, got, ok)
		}
	}
}

func TestFloatNonFinite(t *testing.T) {
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		v := Float(f)
		if v.Kind != Number || v.Num != "" {
			t.Errorf("Float(%v) = %+v, want invalid Number", f, v)
		}
		if _, err := Encode(v); err == nil {
			t.Errorf("Encode(Float(%v)) succeeded, want error", f)
		} else if _, ok := err.(*EncodeError); !ok {
			t.Errorf("Encode(Float(%v)) error type = %T, want *EncodeError", f, err)
		}
		if _, ok := v.AsFloat64(); ok {
			t.Errorf("AsFloat64 on Float(%v) succeeded", f)
		}
	}
}

func TestAsFloat64(t *testing.T) {
	for _, tc := range []struct {
		lit  string
		want float64
		ok   bool
	}{
		{"1.5", 1.5, true},
		{"-2.25e2", -225, true},
		{"1e400", 0, false},
		{"01", 0, false},
		{"", 0, false},
		{"1e-400", 0, true},
	} {
		got, ok := NumberLiteral(tc.lit).AsFloat64()
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("NumberLiteral(%q).AsFloat64() = (%v, %v), want (%v, %v)", tc.lit, got, ok, tc.want, tc.ok)
		}
	}
	if _, ok := StringValue("1").AsFloat64(); ok {
		t.Error("StringValue.AsFloat64 succeeded")
	}
	if f, ok := NumberLiteral("-0").AsFloat64(); !ok || 1/f >= 0 {
		t.Errorf("NumberLiteral(-0).AsFloat64() = (%v, %v), want -0", f, ok)
	}
}
