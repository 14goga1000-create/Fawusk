package json

// Fixed-capacity unsigned big integer helpers used by the exact decimal/float
// conversions in float.go. The capacity covers every intermediate produced for
// inputs in the range accepted by those routines (at most maxSigDigits decimal
// digits, powers of five up to 5^1131 and shifts of a few thousand bits).
const (
	bigLimbs     = 192        // 192 * 32 = 6144 bits
	maxSigDigits = 800        // significant decimal digits kept for exact rounding
	pow5Chunk    = 1220703125 // 5^13, fits in uint32
)

// bigUint is a fixed-capacity unsigned integer stored little-endian in base
// 2^32. Words at indices >= n are logically zero; operations only inspect
// w[:n].
type bigUint struct {
	w [bigLimbs]uint32
	n int
}

func (a *bigUint) setUint64(v uint64) {
	if v == 0 {
		a.n = 0
		return
	}
	a.w[0] = uint32(v)
	if v>>32 != 0 {
		a.w[1] = uint32(v >> 32)
		a.n = 2
	} else {
		a.n = 1
	}
}

func bigFromUint64(v uint64) bigUint {
	var a bigUint
	a.setUint64(v)
	return a
}

func bitLen32(x uint32) int {
	n := 0
	for x != 0 {
		x >>= 1
		n++
	}
	return n
}

func (a *bigUint) bitLen() int {
	if a.n == 0 {
		return 0
	}
	return (a.n-1)*32 + bitLen32(a.w[a.n-1])
}

func (a *bigUint) cmp(b *bigUint) int {
	if a.n != b.n {
		if a.n < b.n {
			return -1
		}
		return 1
	}
	for i := a.n - 1; i >= 0; i-- {
		if a.w[i] != b.w[i] {
			if a.w[i] < b.w[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// mulAddSmall replaces a with a*m + add.
func (a *bigUint) mulAddSmall(m, add uint32) {
	carry := uint64(add)
	for i := 0; i < a.n; i++ {
		v := uint64(a.w[i])*uint64(m) + carry
		a.w[i] = uint32(v)
		carry = v >> 32
	}
	for carry != 0 {
		if a.n >= bigLimbs {
			panic("json: internal big integer overflow")
		}
		a.w[a.n] = uint32(carry)
		a.n++
		carry >>= 32
	}
}

func (a *bigUint) mulSmall(m uint32) {
	a.mulAddSmall(m, 0)
}

// mulAddDecimal replaces a with a*10 + digit.
func (a *bigUint) mulAddDecimal(digit uint32) {
	a.mulAddSmall(10, digit)
}

// setDecimalDigits sets a to the non-negative integer whose decimal digits
// are given by the ASCII bytes in digits. Leading zeros are harmless.
func (a *bigUint) setDecimalDigits(digits []byte) {
	a.n = 0
	for _, c := range digits {
		a.mulAddDecimal(uint32(c - '0'))
	}
}

// setPow5 sets a to 5^exp (exp >= 0).
func (a *bigUint) setPow5(exp int) {
	a.n = 0
	a.setUint64(1)
	for exp >= 13 {
		a.mulSmall(pow5Chunk)
		exp -= 13
	}
	for ; exp > 0; exp-- {
		a.mulSmall(5)
	}
}

// shl shifts a left by bits (bits >= 0).
func (a *bigUint) shl(bits int) {
	if a.n == 0 || bits <= 0 {
		return
	}
	ws := bits / 32
	bs := uint(bits % 32)
	top := a.w[a.n-1] >> (32 - bs) // bs == 0 yields 0: shifts >= 32 give 0
	extra := 0
	if top != 0 {
		extra = 1
	}
	if a.n+ws+extra > bigLimbs {
		panic("json: internal big integer overflow")
	}
	for i := a.n - 1; i >= 0; i-- {
		v := a.w[i] << bs
		if i > 0 {
			v |= a.w[i-1] >> (32 - bs)
		}
		a.w[i+ws] = v
	}
	if extra != 0 {
		a.w[a.n+ws] = top
	}
	for i := 0; i < ws; i++ {
		a.w[i] = 0
	}
	a.n += ws + extra
}

// rsh1 shifts a right by one bit, discarding the low bit.
func (a *bigUint) rsh1() {
	if a.n == 0 {
		return
	}
	for i := 0; i < a.n-1; i++ {
		a.w[i] = (a.w[i] >> 1) | (a.w[i+1] << 31)
	}
	a.w[a.n-1] >>= 1
	if a.w[a.n-1] == 0 {
		a.n--
	}
}

// sub replaces a with a - b; it requires a >= b.
func (a *bigUint) sub(b *bigUint) {
	var borrow uint64
	for i := 0; i < a.n; i++ {
		var bv uint64
		if i < b.n {
			bv = uint64(b.w[i])
		}
		av := uint64(a.w[i])
		if av < bv+borrow {
			a.w[i] = uint32(av - bv - borrow)
			borrow = 1
		} else {
			a.w[i] = uint32(av - bv - borrow)
			borrow = 0
		}
	}
	for a.n > 0 && a.w[a.n-1] == 0 {
		a.n--
	}
}

// bigMul returns a*b.
func bigMul(a, b *bigUint) bigUint {
	var out bigUint
	if a.n == 0 || b.n == 0 {
		return out
	}
	if a.n+b.n > bigLimbs {
		panic("json: internal big integer overflow")
	}
	for i := 0; i < a.n; i++ {
		ai := uint64(a.w[i])
		var carry uint64
		for j := 0; j < b.n; j++ {
			cur := uint64(out.w[i+j]) + ai*uint64(b.w[j]) + carry
			out.w[i+j] = uint32(cur)
			carry = cur >> 32
		}
		out.w[i+b.n] = uint32(carry)
	}
	out.n = a.n + b.n
	for out.n > 0 && out.w[out.n-1] == 0 {
		out.n--
	}
	return out
}

// bigDivMod returns the quotient and remainder of num/den. It requires
// den != 0 and the quotient to fit in 63 bits (all callers scale the operands
// so that the quotient is at most about 1e17).
func bigDivMod(num, den *bigUint) (uint64, bigUint) {
	rem := *num
	if den.n == 0 {
		panic("json: internal division by zero")
	}
	if rem.cmp(den) < 0 {
		return 0, rem
	}
	shift := rem.bitLen() - den.bitLen()
	if shift > 62 {
		panic("json: internal quotient overflow")
	}
	d := *den
	d.shl(shift)
	var q uint64
	for i := shift; i >= 0; i-- {
		q <<= 1
		if rem.cmp(&d) >= 0 {
			rem.sub(&d)
			q |= 1
		}
		d.rsh1()
	}
	return q, rem
}

// bigScaledDivMod computes floor and remainder of (num/den) * 2^shift, where
// shift may be negative. It returns the quotient, the remainder and the
// divisor that was actually used (scaled denominator), for rounding.
func bigScaledDivMod(num, den *bigUint, shift int) (q uint64, rem, usedDen bigUint) {
	n := *num
	d := *den
	if shift >= 0 {
		n.shl(shift)
	} else {
		d.shl(-shift)
	}
	q, rem = bigDivMod(&n, &d)
	return q, rem, d
}

// roundHalfEven rounds q + rem/den to the nearest integer, breaking exact
// ties towards an even q. It requires 0 <= rem < den.
func roundHalfEven(q uint64, rem, den *bigUint) uint64 {
	twice := *rem
	twice.shl(1)
	c := twice.cmp(den)
	if c > 0 || (c == 0 && q&1 != 0) {
		return q + 1
	}
	return q
}
