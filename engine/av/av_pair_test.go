package av

import "testing"

func TestAVPairMaskParity(t *testing.T) {
	pats := [][]byte{[]byte("curl "), []byte("certutil"), []byte("reg add "), []byte("powershell"), []byte("http://")}
	ids := []int32{1, 2, 3, 4, 5}
	m := avBuildAC(pats, ids)
	if !m.pairOK {
		t.Fatal("pair filter not enabled")
	}
	d := *m
	d.pairOK = false
	lines := []string{
		"", "c", "curl", "CURL ", "curl x", "cUrL ", "reg", "REG ADD x",
		"certutil.exe", "CERTUTIL", "xpowershellx", "http://x", "HTTP://X",
		"normal text line with punctuation !@#$%^&*()", "powershell curl http://x",
		"c\x00url ", "\xff\xfeCURL ", "curl \n certutil",
	}
	for _, line := range lines {
		for _, fold := range []bool{true, false} {
			got := m.scanLineMask([]byte(line), fold)
			want := d.scanLineMask([]byte(line), fold)
			if got != want {
				t.Fatalf("line %q fold=%v: got %#x want %#x", line, fold, got, want)
			}
		}
	}
}

func TestAVPairHalfMask(t *testing.T) {
	m := avBuildAC([][]byte{[]byte("curl "), []byte("reg add ")}, []int32{1, 2})
	d := *m
	d.pairOK = false
	line := []byte("xx REG ADD yy CURL zz")
	if got, want := m.scanLineMask(line, true), d.scanLineMask(line, true); got != want || got != 0b110 {
		t.Fatalf("got %#x want %#x", got, want)
	}
}
