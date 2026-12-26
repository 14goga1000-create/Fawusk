package av

func avLowerByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

func avFoldAt(data []byte, pos int, lowerNeedle string) bool {
	if pos < 0 || pos+len(lowerNeedle) > len(data) {
		return false
	}
	for i := 0; i < len(lowerNeedle); i++ {
		if avLowerByte(data[pos+i]) != lowerNeedle[i] {
			return false
		}
	}
	return true
}

func avIsWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

func avIsRegexSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

func avIsHexByte(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func avIsB64Byte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '+' || c == '/'
}

func avIsDigitByte(c byte) bool { return c >= '0' && c <= '9' }

func avWordBoundaryAfter(data []byte, pos int) bool {
	return pos >= len(data) || !avIsWordByte(data[pos])
}

func avWordBoundaryBefore(data []byte, pos int) bool {
	return pos <= 0 || !avIsWordByte(data[pos-1])
}
