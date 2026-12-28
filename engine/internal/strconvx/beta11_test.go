package strconvx

import (
	"strconv"
	"testing"
)

func TestBeta11ParsePrefixUnderscoreParity(t *testing.T) {
	for _, s := range []string{"0x_1", "0X_FF", "0b_101", "0o_7", "0_1", "0__1", "0_x1", "0x_1_", "0x_"} {
		want, werr := strconv.ParseUint(s, 0, 64)
		got, gerr := ParseUint(s, 0, 64)
		if (werr != nil) != (gerr != nil) || (werr == nil && want != got) {
			t.Errorf("ParseUint(%q) = %d,%v; want %d,%v", s, got, gerr, want, werr)
		}
		wanti, werri := strconv.ParseInt("-"+s, 0, 64)
		goti, gerri := ParseInt("-"+s, 0, 64)
		if (werri != nil) != (gerri != nil) || (werri == nil && wanti != goti) {
			t.Errorf("ParseInt(%q) = %d,%v; want %d,%v", "-"+s, goti, gerri, wanti, werri)
		}
	}
}
