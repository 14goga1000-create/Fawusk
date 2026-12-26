package sortx

import (
	"math/rand"
	"sort"
	"testing"
)

func TestSliceParity(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	for iter := 0; iter < 200; iter++ {
		n := rng.Intn(80)
		a := make([]int, n)
		for i := range a {
			a[i] = rng.Intn(1000)
		}
		b := append([]int(nil), a...)
		Slice(a, func(i, j int) bool { return a[i] < a[j] })
		sort.Slice(b, func(i, j int) bool { return b[i] < b[j] })
		for i := range a {
			if a[i] != b[i] {
				t.Fatalf("iter %d mismatch at %d: got %v want %v", iter, i, a, b)
			}
		}
		type rec struct {
			name string
			val  int
		}
		src := make([]rec, n)
		for i := range src {
			src[i] = rec{name: string(rune('a' + rng.Intn(26))), val: rng.Intn(50)}
		}
		src2 := append([]rec(nil), src...)
		Slice(src, func(i, j int) bool {
			if src[i].name != src[j].name {
				return src[i].name < src[j].name
			}
			return src[i].val < src[j].val
		})
		sort.Slice(src2, func(i, j int) bool {
			if src2[i].name != src2[j].name {
				return src2[i].name < src2[j].name
			}
			return src2[i].val < src2[j].val
		})
		for i := range src {
			if src[i] != src2[i] {
				t.Fatalf("struct mismatch at %d: got %v want %v", i, src, src2)
			}
		}
	}
}

func BenchmarkSliceInts10k(b *testing.B) {
	rng := rand.New(rand.NewSource(1))
	src := make([]int, 10000)
	for i := range src {
		src[i] = rng.Intn(1 << 30)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a := append([]int(nil), src...)
		Slice(a, func(i, j int) bool { return a[i] < a[j] })
	}
}
