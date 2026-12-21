package main

import (
	"encoding/binary"
)

const (
	avV2OVBAMaxStream = 8 << 20
	avV2OVBAChunkSize = 4096
)

// avV2OVBADecompress decodes one MS-OVBA CompressedContainer (signature 0x01).
// It never executes or allocates beyond limit and rejects malformed chunks.
func avV2OVBADecompress(data []byte, limit int) ([]byte, bool) {
	if len(data) < 3 || data[0] != 0x01 {
		return nil, false
	}
	if limit <= 0 || limit > avV2OVBAMaxStream {
		limit = avV2OVBAMaxStream
	}
	out := make([]byte, 0, min(len(data)*4, 1<<16))
	p := 1
	for p < len(data) {
		if p+2 > len(data) {
			return nil, false
		}
		hdr := int(binary.LittleEndian.Uint16(data[p:]))
		p += 2
		size := (hdr & 0x0FFF) + 3
		if (hdr>>12)&0x7 != 3 || p+size-2 > len(data) {
			return nil, false
		}
		chunkEnd := p + size - 2
		if hdr&0x8000 == 0 {
			n := size - 2
			if n > avV2OVBAChunkSize || len(out)+n > limit {
				return nil, false
			}
			out = append(out, data[p:p+n]...)
			p = chunkEnd
			continue
		}
		chunkStart := len(out)
		flag, bits := byte(0), 0
		for p < chunkEnd {
			if bits == 0 {
				flag = data[p]
				p++
				bits = 8
			}
			if flag&1 == 0 {
				if p >= chunkEnd || len(out) >= limit || len(out)-chunkStart >= avV2OVBAChunkSize {
					return nil, false
				}
				out = append(out, data[p])
				p++
			} else {
				if p+2 > chunkEnd {
					return nil, false
				}
				tok := int(binary.LittleEndian.Uint16(data[p:]))
				p += 2
				off := (tok & 0x0FFF) + 1
				lng := ((tok >> 12) & 0x0F) + 3
				if off > len(out)-chunkStart || len(out)-chunkStart+lng > avV2OVBAChunkSize || len(out)+lng > limit {
					return nil, false
				}
				for k := 0; k < lng; k++ {
					out = append(out, out[len(out)-off])
				}
			}
			flag >>= 1
			bits--
		}
		p = chunkEnd
	}
	return out, true
}
