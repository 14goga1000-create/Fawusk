package mathx

import (
	"math"
	"math/rand"
	"testing"
)

func TestLog2RoundParity(t *testing.T) {
	if !math.IsInf(Log2(0), -1) || !math.IsNaN(Log2(-1)) || !math.IsNaN(Log2(math.NaN())) || !math.IsInf(Log2(math.Inf(1)), 1) {
		t.Fatalf("Log2 specials mismatch")
	}
	rng := rand.New(rand.NewSource(11))
	for i := 0; i < 5000; i++ {
		x := math.Ldexp(1+rng.Float64(), rng.Intn(600)-300)
		got, want := Log2(x), math.Log2(x)
		if d := math.Abs(got - want); d > 1e-9*(1+math.Abs(want)) {
			t.Fatalf("Log2(%g) got %g want %g", x, got, want)
		}
	}
	for i := 0; i < 5000; i++ {
		x := (rng.Float64() - 0.5) * math.Ldexp(1, rng.Intn(60))
		if rng.Intn(3) == 0 {
			x = math.Trunc(x) + 0.5
		}
		got, want := Round(x), math.Round(x)
		if got != want {
			t.Fatalf("Round(%g) got %g want %g", x, got, want)
		}
	}
	if !math.IsNaN(Round(math.NaN())) || !math.IsInf(Round(math.Inf(-1)), -1) {
		t.Fatalf("Round specials mismatch")
	}
}
