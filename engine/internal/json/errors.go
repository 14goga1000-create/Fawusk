package json

// SyntaxError reports malformed JSON input. Offset is the zero-based byte
// offset in the input where the problem was detected.
type SyntaxError struct {
	Offset int
	Msg    string
}

// Error implements the error interface.
func (e *SyntaxError) Error() string {
	return e.Msg + " at byte " + itoa(e.Offset)
}

// EncodeError reports a Value that cannot be serialized as JSON, such as a
// Number whose literal is not valid JSON number syntax, an unknown Kind, or a
// value nested deeper than MaxDepth.
type EncodeError struct {
	Msg string
}

// Error implements the error interface.
func (e *EncodeError) Error() string {
	return e.Msg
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

// formatUint64 appends the base-10 representation of v to dst.
func appendUint64(dst []byte, v uint64) []byte {
	if v == 0 {
		return append(dst, '0')
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return append(dst, buf[i:]...)
}

// uint64String returns the base-10 representation of v.
func uint64String(v uint64) string {
	var buf [20]byte
	return string(appendUint64(buf[:0], v))
}
