package sevenzip

import (
	"encoding/binary"
	"fmt"
)

// BCJ x86 (branch/call/jump converter) for E8/E9 opcodes.
var (
	x86AllowedStatus = [8]bool{true, true, true, false, true, false, false, false}
	x86MaskBitNum    = [8]uint32{0, 1, 2, 2, 3, 3, 3, 3}
)

func x86TestMSByte(b byte) bool { return b == 0 || b == 0xFF }

// x86Convert converts x86 CALL/JMP instructions in place. When encoding is
// false it turns relative targets into absolute addresses.
func x86Convert(data []byte, ip uint32, encoding bool) {
	size := len(data)
	if size < 5 {
		return
	}
	bufferPos := 0
	prevMask := uint32(0)
	prevPos := -1
	limit := size - 4
	ip += 5
	for {
		p := bufferPos
		for ; p < limit; p++ {
			if data[p]&0xFE == 0xE8 {
				break
			}
		}
		bufferPos = p
		if p >= limit {
			break
		}
		offset := bufferPos - prevPos
		if offset > 3 {
			prevMask = 0
		} else {
			prevMask = (prevMask << uint(offset-1)) & 0x7
			if prevMask != 0 {
				b := data[bufferPos+4-int(x86MaskBitNum[prevMask])]
				if !x86AllowedStatus[prevMask] || x86TestMSByte(b) {
					prevPos = bufferPos
					prevMask = ((prevMask << 1) & 0x7) | 1
					bufferPos++
					continue
				}
			}
		}
		prevPos = bufferPos
		if x86TestMSByte(data[bufferPos+4]) {
			src := uint32(data[bufferPos+4])<<24 | uint32(data[bufferPos+3])<<16 |
				uint32(data[bufferPos+2])<<8 | uint32(data[bufferPos+1])
			var dest uint32
			for {
				if encoding {
					dest = (ip + uint32(bufferPos)) + src
				} else {
					dest = src - (ip + uint32(bufferPos))
				}
				if prevMask == 0 {
					break
				}
				index := uint(x86MaskBitNum[prevMask]) * 8
				if !x86TestMSByte(byte(dest >> (24 - index))) {
					break
				}
				src = dest ^ ((1 << (32 - index)) - 1)
			}
			data[bufferPos+4] = byte(^(((dest >> 24) & 1) - 1))
			data[bufferPos+3] = byte(dest >> 16)
			data[bufferPos+2] = byte(dest >> 8)
			data[bufferPos+1] = byte(dest)
			bufferPos += 5
			prevMask = 0
			continue
		}
		prevPos = bufferPos
		prevMask = ((prevMask << 1) & 0x7) | 1
		bufferPos++
	}
}

func decodeBCJX86(props, in []byte, outSize uint64) ([]byte, error) {
	if uint64(len(in)) != outSize {
		return nil, fmt.Errorf("%w: BCJ x86 input size %d does not match output size %d", ErrCorrupt, len(in), outSize)
	}
	var ip uint32
	switch len(props) {
	case 0:
	case 4:
		ip = binary.LittleEndian.Uint32(props)
	default:
		return nil, fmt.Errorf("%w: BCJ x86 properties must be empty or 4 bytes", ErrCorrupt)
	}
	out := make([]byte, len(in))
	copy(out, in)
	x86Convert(out, ip, false)
	return out, nil
}

// decodeDelta undoes the 7z Delta filter. props[0]+1 is the byte distance.
func decodeDelta(props, in []byte, outSize uint64) ([]byte, error) {
	if len(props) != 1 {
		return nil, fmt.Errorf("%w: Delta coder needs 1 property byte, got %d", ErrCorrupt, len(props))
	}
	if uint64(len(in)) != outSize {
		return nil, fmt.Errorf("%w: Delta input size %d does not match output size %d", ErrCorrupt, len(in), outSize)
	}
	dist := int(props[0]) + 1
	out := make([]byte, len(in))
	var hist [256]byte
	for i := 0; i < len(out); i++ {
		v := in[i] + hist[(i-dist)&0xFF]
		out[i] = v
		hist[i&0xFF] = v
	}
	return out, nil
}

// decodeBCJ2 decodes the x86 BCJ2 filter. The four inputs are the main byte
// stream, the CALL target stream, the JMP target stream and the range coder
// control stream. Each converted target is stored big-endian and is converted
// to an absolute little-endian address relative to the output position.
func decodeBCJ2(main, call, jump, rc []byte, outSize uint64) ([]byte, error) {
	if outSize > maxFolderSize {
		return nil, fmt.Errorf("%w: BCJ2 output too large", ErrCorrupt)
	}
	if len(rc) < 5 {
		return nil, fmt.Errorf("%w: BCJ2 range coder stream too short", ErrCorrupt)
	}
	if rc[0] != 0 {
		return nil, fmt.Errorf("%w: invalid BCJ2 range coder start byte", ErrCorrupt)
	}
	code := binary.BigEndian.Uint32(rc[1:5])
	if code == 0xFFFFFFFF {
		return nil, fmt.Errorf("%w: invalid BCJ2 range coder state", ErrCorrupt)
	}
	rng := uint32(0xFFFFFFFF)
	rcPos := 5
	var probs [258]uint16
	for i := range probs {
		probs[i] = probInit
	}
	out := make([]byte, 0, int(minU64(outSize, 1<<20)))
	mainPos, callPos, jumpPos := 0, 0, 0
	var prev byte
	for uint64(len(out)) < outSize {
		if mainPos >= len(main) {
			return nil, fmt.Errorf("%w: BCJ2 main stream truncated", ErrCorrupt)
		}
		b := main[mainPos]
		mainPos++
		probIdx := -1
		isCall := false
		switch {
		case b == 0xE8:
			probIdx = int(prev) + 2
			isCall = true
		case b == 0xE9:
			probIdx = 1
		case prev == 0x0F && b&0xF0 == 0x80:
			probIdx = 0
		}
		out = append(out, b)
		prev = b
		if probIdx < 0 {
			continue
		}
		if rng < rangeTopValue {
			if rcPos >= len(rc) {
				return nil, fmt.Errorf("%w: BCJ2 range coder stream truncated", ErrCorrupt)
			}
			rng <<= 8
			code = code<<8 | uint32(rc[rcPos])
			rcPos++
		}
		ttt := uint32(probs[probIdx])
		bound := (rng >> probBits) * ttt
		if code < bound {
			rng = bound
			probs[probIdx] = uint16(ttt + ((probTotal - ttt) >> probMoveBits))
			continue
		}
		rng -= bound
		code -= bound
		probs[probIdx] = uint16(ttt - (ttt >> probMoveBits))

		var src []byte
		var sp *int
		if isCall {
			src, sp = call, &callPos
		} else {
			src, sp = jump, &jumpPos
		}
		if *sp+4 > len(src) {
			return nil, fmt.Errorf("%w: BCJ2 branch target stream truncated", ErrCorrupt)
		}
		val := binary.BigEndian.Uint32(src[*sp:])
		*sp += 4
		if uint64(len(out))+4 > outSize {
			return nil, fmt.Errorf("%w: BCJ2 output overrun", ErrCorrupt)
		}
		val -= uint32(len(out)) + 4
		out = append(out, byte(val), byte(val>>8), byte(val>>16), byte(val>>24))
		prev = byte(val >> 24)
	}
	return out, nil
}
