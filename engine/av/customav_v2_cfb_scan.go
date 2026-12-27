package av

import (
	"engine/v2/internal/bytex"
	"engine/v2/internal/contextx"
)

func avV2CFBScanMacros(ctx contextx.Context, data []byte) (auto bool, calls []string) {
	c, ok := avV2CFBOpen(data)
	if !ok {
		return false, nil
	}
	scanned := 0
	decodedTotal := 0
	for _, e := range c.entries {
		if ctx != nil && ctx.Err() != nil {
			return auto, avUniqueStrings(calls)
		}
		if e.typ != 2 || e.size == 0 {
			continue
		}
		if scanned >= 128 {
			break
		}
		scanned++
		stream, ok := c.readStream(e)
		if !ok || len(stream) == 0 {
			continue
		}
		text := stream
		if stream[0] == 0x01 {
			dec, ok := avV2OVBADecompress(stream, avV2OVBAMaxStream)
			if !ok || len(dec) == 0 {
				continue
			}
			text = bytex.TrimRight(dec, "\x00")
		} else if !avV2LooksText(stream) {
			continue
		}
		if len(text) > 8<<20 || decodedTotal+len(text) > 16<<20 {
			continue
		}
		decodedTotal += len(text)
		if !avV2LooksText(text) {
			continue
		}
		a, cs := avV2OfficeScanMacro(text)
		if a {
			auto = true
		}
		calls = append(calls, cs...)
	}
	return auto, avUniqueStrings(calls)
}
