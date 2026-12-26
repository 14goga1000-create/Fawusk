package pattern

// Error describes a pattern compile error. Offset is the byte offset in the
// pattern where parsing stopped (0 for size/limit errors).
type Error struct {
	Offset int
	Msg    string
}

func (e *Error) Error() string {
	return "pattern: " + e.Msg + " at offset " + itoa(e.Offset)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [24]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
