package encode

var base64StdPair [4096]uint16
var base64URLPair [4096]uint16

func init() {
	for i := 0; i < 4096; i++ {
		a, b := i>>6, i&63
		base64StdPair[i] = uint16(base64AlphabetStandard[a])<<8 | uint16(base64AlphabetStandard[b])
		base64URLPair[i] = uint16(base64AlphabetURL[a])<<8 | uint16(base64AlphabetURL[b])
	}
}
