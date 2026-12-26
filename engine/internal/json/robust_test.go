package json

import (
	"math/rand"
	"testing"
)

func jsonRobustParse(t *testing.T, src []byte) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Parse panic on %d bytes: %v", len(src), r)
		}
	}()
	_, _ = Parse(src)
}

func TestParseMutatedNoPanic(t *testing.T) {
	valid := [][]byte{
		[]byte(`{"a":[1,2,{"b":"x\u00e9\uD83D\uDE00"}],"flag":true,"n":-1.25e3}`),
		[]byte(`[null,false,"esc\"\\\/\b\f\n\r\t",0,1234567890123456789]`),
		[]byte(`{"nested":{"obj":{"arr":[[[]]]}}}`),
	}
	rng := rand.New(rand.NewSource(1901))
	for _, src := range valid {
		for i := 0; i < 64; i++ {
			mut := append([]byte(nil), src...)
			if i&1 == 0 && len(mut) > 0 {
				mut[rng.Intn(len(mut))] ^= byte(1 + rng.Intn(255))
			} else if len(mut) > 1 {
				mut = mut[:rng.Intn(len(mut))]
			}
			jsonRobustParse(t, mut)
		}
		for i := 0; i < 64; i++ {
			raw := make([]byte, rng.Intn(512))
			rng.Read(raw)
			jsonRobustParse(t, raw)
		}
	}
}
