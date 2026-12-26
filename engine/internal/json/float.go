package json

// This file implements exact decimal-to-float64 parsing and shortest
// round-trip float64-to-decimal formatting without importing strconv or math.
// Common inputs (at most 15 significant digits and a decimal exponent in
// [-22, 22]) take a single-hardware-operation fast path; everything else is
// rounded with fixed-capacity big integer arithmetic.

const (
	pow2MinExp = -1074
	pow2MaxExp = 1023
)

// pow2Table[i] holds 2^(i + pow2MinExp) for i in [0, pow2MaxExp-pow2MinExp].
// Every entry is an exactly representable power of two (the smallest is the
// minimum subnormal 2^-1074, the largest is 2^1023).
var pow2Table = makePow2Table()

func makePow2Table() [pow2MaxExp - pow2MinExp + 1]float64 {
	var t [pow2MaxExp - pow2MinExp + 1]float64
	const one = -pow2MinExp
	t[one] = 1
	for i := one + 1; i < len(t); i++ {
		t[i] = t[i-1] * 2
	}
	for i := one - 1; i >= 0; i-- {
		t[i] = t[i+1] / 2
	}
	return t
}

func pow2(exp int) float64 {
	return pow2Table[exp-pow2MinExp]
}

// pow10Table[k] holds 10^k exactly for 0 <= k <= 22.
var pow10Table = [23]float64{
	1e0, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11,
	1e12, 1e13, 1e14, 1e15, 1e16, 1e17, 1e18, 1e19, 1e20, 1e21, 1e22,
}

// signedZero returns +0 or -0 depending on neg.
func signedZero(neg bool) float64 {
	zero := 0.0
	if neg {
		return -zero
	}
	return zero
}

// decimalScan holds the scanned form of an RFC 8259 number literal: its sign,
// the first maxSigDigits significant digits (ASCII, without leading zeros),
// whether any non-zero digit after those was dropped, the base-10 exponent e10
// of the last stored digit, and a few positional fields used by the fast path.
type decimalScan struct {
	neg         bool
	zero        bool
	digits      [maxSigDigits + 1]byte
	n           int
	sticky      bool
	e10         int64
	totalDigits int64
}

// scanDecimal validates JSON number syntax and extracts its decimal fields.
func scanDecimal(s string, d *decimalScan) bool {
	i := 0
	d.neg = false
	if i < len(s) && s[i] == '-' {
		d.neg = true
		i++
	}
	intStart := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	intLen := i - intStart
	if intLen == 0 {
		return false
	}
	if intLen > 1 && s[intStart] == '0' {
		return false
	}
	fracStart := i
	fracLen := 0
	if i < len(s) && s[i] == '.' {
		i++
		fracStart = i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		fracLen = i - fracStart
		if fracLen == 0 {
			return false
		}
	}
	exp := int64(0)
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		expNeg := false
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			expNeg = s[i] == '-'
			i++
		}
		ds := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			if exp < 1000000 {
				exp = exp*10 + int64(s[i]-'0')
				if exp > 1000000 {
					exp = 1000000
				}
			}
			i++
		}
		if i == ds {
			return false
		}
		if expNeg {
			exp = -exp
		}
	}
	if i != len(s) {
		return false
	}

	d.n = 0
	d.sticky = false
	d.zero = false
	d.totalDigits = int64(intLen + fracLen)
	started := false
	jFirst := int64(0)
	il := int64(intLen)
	for k := int64(0); k < d.totalDigits; k++ {
		var c byte
		if k < il {
			c = s[intStart+int(k)]
		} else {
			c = s[fracStart+int(k-il)]
		}
		if !started {
			if c == '0' {
				continue
			}
			started = true
			jFirst = k
			d.digits[0] = c
			d.n = 1
			continue
		}
		if d.n < maxSigDigits {
			d.digits[d.n] = c
			d.n++
		} else if c != '0' {
			d.sticky = true
		}
	}
	if !started {
		d.zero = true
		return true
	}
	// Place value of the last stored digit, accounting for dropped trailing
	// digits (which are all zero when sticky is false).
	d.e10 = exp - int64(fracLen) + (d.totalDigits - (jFirst + int64(d.n)))
	return true
}

// parseFloat converts a JSON number literal to the nearest float64 using
// round-half-to-even. It returns (value, true) on success and (0, false) if
// s is not valid JSON number syntax or overflows float64; values that
// underflow to zero return (±0, true), including the sign of negative zero.
func parseFloat(s string) (float64, bool) {
	var d decimalScan
	if !scanDecimal(s, &d) {
		return 0, false
	}
	return decimalToFloat(&d)
}

func decimalToFloat(d *decimalScan) (float64, bool) {
	if d.zero {
		return signedZero(d.neg), true
	}
	// Exact single-rounding fast path: the mantissa is exactly representable
	// in float64 and the power of ten is an exactly representable float64.
	if d.n <= 15 && d.e10 >= -22 && d.e10 <= 22 {
		var mant uint64
		for i := 0; i < d.n; i++ {
			mant = mant*10 + uint64(d.digits[i]-'0')
		}
		var f float64
		if d.e10 >= 0 {
			f = float64(mant) * pow10Table[d.e10]
		} else {
			f = float64(mant) / pow10Table[-d.e10]
		}
		if d.neg {
			f = -f
		}
		return f, true
	}

	// Exact path. Fold the sticky tail into the last kept digit; this can add
	// at most one digit via carry and keeps the rounding decision exact
	// because binary midpoints need far fewer than maxSigDigits digits.
	n := d.n
	if d.sticky {
		i := n - 1
		for i >= 0 && d.digits[i] == '9' {
			d.digits[i] = '0'
			i--
		}
		if i >= 0 {
			d.digits[i]++
		} else {
			d.digits[0] = '1'
			for k := 1; k <= n; k++ {
				d.digits[k] = '0'
			}
			n++
		}
	}
	order := int64(n) + d.e10
	if order > 309 {
		return 0, false // certainly overflows float64
	}
	if order < -324 {
		return signedZero(d.neg), true // certainly rounds to zero
	}
	e10 := int(d.e10)

	var num, den bigUint
	num.setDecimalDigits(d.digits[:n])
	den.setUint64(1)
	if e10 > 0 {
		var p5 bigUint
		p5.setPow5(e10)
		num = bigMul(&num, &p5)
	} else if e10 < 0 {
		den.setPow5(-e10)
	}
	// value = num / den * 2^e10.

	// floor(log2(num/den)).
	fl := num.bitLen() - den.bitLen()
	if fl >= 0 {
		sd := den
		sd.shl(fl)
		if num.cmp(&sd) < 0 {
			fl--
		}
	} else {
		sn := num
		sn.shl(-fl)
		if sn.cmp(&den) < 0 {
			fl--
		}
	}
	kk := int64(fl) + int64(e10)
	if kk > 1023 {
		return 0, false // overflow
	}
	if kk < -1075 {
		return signedZero(d.neg), true
	}

	var f float64
	if kk < -1022 {
		// Subnormal: round value * 2^1074 to an integer M.
		shift := e10 + 1074
		q, rem, usedDen := bigScaledDivMod(&num, &den, shift)
		m := roundHalfEven(q, &rem, &usedDen)
		if m == 0 {
			return signedZero(d.neg), true
		}
		f = float64(m) * pow2(-1074)
	} else {
		// Normal: round value / 2^(kk-52) to a 53-bit integer M.
		shift := e10 - int(kk) + 52
		q, rem, usedDen := bigScaledDivMod(&num, &den, shift)
		m := roundHalfEven(q, &rem, &usedDen)
		if m == uint64(1)<<53 {
			m >>= 1
			kk++
		}
		if kk > 1023 {
			return 0, false // rounding overflowed to infinity
		}
		f = float64(m) * pow2(int(kk)-52)
	}
	if d.neg {
		f = -f
	}
	return f, true
}

func bitLen64(x uint64) int {
	n := 0
	for x != 0 {
		x >>= 1
		n++
	}
	return n
}

// decomposeFloat splits a positive finite f into f = m * 2^exp2 exactly,
// where m is an integer and either 2^52 <= m < 2^53 (normal) or
// 0 < m < 2^52 with exp2 = -1074 (subnormal).
func decomposeFloat(f float64) (uint64, int) {
	if f < pow2(-1022) {
		return uint64(f / pow2(-1074)), -1074
	}
	lo, hi := -1022, 1023
	for lo < hi {
		mid := lo + (hi-lo+1)/2
		if pow2(mid) <= f {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return uint64(f / pow2(lo-52)), lo - 52
}

func pow10Uint(n int) uint64 {
	p := uint64(1)
	for i := 0; i < n; i++ {
		p *= 10
	}
	return p
}

// formatDecimalInt formats the exact decimal value c * 10^exp using digits
// and plain/scientific thresholds, without a sign.
func formatDecimalInt(c uint64, exp int) string {
	ds := uint64String(c)
	e := exp + len(ds) - 1
	return formatDecimalDigits(ds, e)
}

// formatDecimalDigits formats the positive number whose significant digits
// are digits (no leading zeros) and whose first digit has decimal exponent e
// (value in [10^e, 10^(e+1))). Trailing zeros are removed. Plain notation is
// used for -6 <= e < 21, scientific notation with an explicit exponent sign
// and no leading exponent zeros otherwise, matching encoding/json's style.
func formatDecimalDigits(digits string, e int) string {
	for len(digits) > 1 && digits[len(digits)-1] == '0' {
		digits = digits[:len(digits)-1]
	}
	var buf []byte
	if e >= -6 && e < 21 {
		if e >= 0 {
			if len(digits) > e+1 {
				buf = make([]byte, 0, len(digits)+1)
				buf = append(buf, digits[:e+1]...)
				buf = append(buf, '.')
				buf = append(buf, digits[e+1:]...)
			} else {
				buf = make([]byte, 0, e+1)
				buf = append(buf, digits...)
				for i := len(digits); i <= e; i++ {
					buf = append(buf, '0')
				}
			}
		} else {
			buf = make([]byte, 0, len(digits)+2-e)
			buf = append(buf, '0', '.')
			for i := 0; i < -e-1; i++ {
				buf = append(buf, '0')
			}
			buf = append(buf, digits...)
		}
	} else {
		buf = make([]byte, 0, len(digits)+8)
		buf = append(buf, digits[0])
		if len(digits) > 1 {
			buf = append(buf, '.')
			buf = append(buf, digits[1:]...)
		}
		buf = append(buf, 'e')
		if e >= 0 {
			buf = append(buf, '+')
			buf = appendUint64(buf, uint64(e))
		} else {
			buf = append(buf, '-')
			buf = appendUint64(buf, uint64(-e))
		}
	}
	return string(buf)
}

// roundScaled returns roundHalfEven(m * 2^exp2 * 10^k10) using exact big
// integer arithmetic. The result must fit comfortably in 63 bits (all callers
// choose k10 so that the scaled value is around 10^16 or 1e17).
func roundScaled(m uint64, exp2, k10 int) uint64 {
	var num, den bigUint
	num.setUint64(m)
	den.setUint64(1)
	shift2 := exp2 + k10
	if k10 >= 0 {
		var p5 bigUint
		p5.setPow5(k10)
		num = bigMul(&num, &p5)
	} else {
		den.setPow5(-k10)
	}
	q, rem, usedDen := bigScaledDivMod(&num, &den, shift2)
	return roundHalfEven(q, &rem, &usedDen)
}

// formatFloat returns the shortest decimal string that parses back to f
// under round-half-to-even, using the same plain/scientific thresholds as
// encoding/json. Negative zero formats as "-0". It returns ok=false for NaN
// and infinities.
func formatFloat(f float64) (string, bool) {
	if f-f != 0 {
		return "", false // NaN or ±Inf
	}
	if f == 0 {
		if 1/f < 0 {
			return "-0", true
		}
		return "0", true
	}
	neg := f < 0
	if neg {
		f = -f
	}

	m, exp2 := decomposeFloat(f)
	b := bitLen64(m) - 1 + exp2

	// Generate the correctly rounded 17-significant-digit decimal:
	// s17 = round(f * 10^(17-d10)) with 10^16 <= s17 < 10^17.
	d10 := int(float64(b)*0.30102999566398119521) + 1
	var s17 uint64
	for iter := 0; ; iter++ {
		if iter > 8 {
			return "", false
		}
		k10 := 17 - d10
		s := roundScaled(m, exp2, k10)
		if s >= 100000000000000000 { // >= 1e17
			d10++
			continue
		}
		if s < 10000000000000000 { // < 1e16
			d10--
			continue
		}
		s17 = s
		break
	}

	// The 17-digit value s17 * 10^(d10-17) must round-trip; then try shorter
	// digit counts from 16 down to 1. Round-trippability is monotone in the
	// digit count, so the first k where neither of the two bracketing k-digit
	// decimals round-trips ends the search.
	bestCand := s17
	bestExp := d10 - 17
	if got, ok := parseFloat(formatDecimalInt(bestCand, bestExp)); !ok || got != f {
		return "", false
	}
	for k := 16; k >= 1; k-- {
		p := pow10Uint(17 - k)
		lower := s17 / p
		rem := s17 % p
		upper := lower + 1
		half := p >> 1
		rounded := lower
		if rem > half {
			rounded = upper
		} else if rem == half {
			// s17 is the 17-digit rounding of f, so at an exact half-way
			// remainder the true side depends on the discarded tail; recompute
			// the nearest k-digit value from the exact binary value of f.
			rounded = roundScaled(m, exp2, k-d10)
		}
		if got, ok := parseFloat(formatDecimalInt(rounded, d10-k)); !ok || got != f {
			break
		}
		bestCand = rounded
		bestExp = d10 - k
	}
	out := formatDecimalInt(bestCand, bestExp)
	if neg {
		return "-" + out, true
	}
	return out, true
}
