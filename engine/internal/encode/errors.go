package encode

// DecodeError reports malformed encoded input. Pos is the zero-based byte
// offset in the input where the problem was detected.
type DecodeError struct {
	Pos int
	Msg string
}

// Error implements the error interface.
func (e *DecodeError) Error() string {
	return e.Msg + " at byte " + itoa(e.Pos)
}

// itoa formats an int in base 10 without importing strconv.
func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	var buf [24]byte
	i := len(buf)
	var u uint64
	if neg {
		u = uint64(-(v + 1)) + 1
	} else {
		u = uint64(v)
	}
	for u > 0 {
		i--
		buf[i] = byte('0' + u%10)
		u /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
