package encode

var base64StdPair [4096]uint16
var base64URLPair [4096]uint16

type base64Dec4 [4][256]uint32

func makeBase64Dec4(alphabet string) *base64Dec4 {
	t := new(base64Dec4)
	for c := 0; c < 256; c++ {
		for k := 0; k < 4; k++ {
			t[k][c] = 1 << 31
		}
	}
	for i := 0; i < len(alphabet); i++ {
		v := uint32(i)
		t[0][alphabet[i]] = v << 18
		t[1][alphabet[i]] = v << 12
		t[2][alphabet[i]] = v << 6
		t[3][alphabet[i]] = v
	}
	return t
}

var (
	base64StdDec4 = makeBase64Dec4(base64AlphabetStandard)
	base64URLDec4 = makeBase64Dec4(base64AlphabetURL)
)

func init() {
	for i := 0; i < 4096; i++ {
		a, b := i>>6, i&63
		base64StdPair[i] = uint16(base64AlphabetStandard[a])<<8 | uint16(base64AlphabetStandard[b])
		base64URLPair[i] = uint16(base64AlphabetURL[a])<<8 | uint16(base64AlphabetURL[b])
	}
}
