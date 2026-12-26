package mathx

func Log2(x float64) float64 {
	if x != x {
		return x
	}
	if x < 0 {
		var z float64
		return z / z
	}
	if x == 0 {
		var z float64
		return -1 / z
	}
	var z float64
	inf := 1 / z
	if x >= inf {
		return inf
	}
	exp := 0
	for x >= 2 {
		x *= 0.5
		exp++
	}
	for x < 1 {
		x *= 2
		exp--
	}
	// log(m) via atanh series, m in [1,2), |z| <= 1/3.
	z = (x - 1) / (x + 1)
	z2 := z * z
	term := z
	sum := 0.0
	for k := 1; k <= 25; k += 2 {
		sum += term / float64(k)
		term *= z2
	}
	const invLn2 = 1.4426950408889634074
	return float64(exp) + 2*sum*invLn2
}

func Round(x float64) float64 {
	if x != x {
		return x
	}
	const limit = 1 << 52
	if x >= limit || x <= -limit || x == 0 {
		return x
	}
	if x > 0 {
		f := float64(int64(x))
		if x-f >= 0.5 {
			return f + 1
		}
		return f
	}
	f := float64(int64(x))
	if f-x >= 0.5 {
		return f - 1
	}
	return f
}
