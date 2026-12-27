package av

import (
	"engine/v2/av/internal/compat"
	"engine/v2/internal/strconvx"
	"engine/v2/internal/strx"
	"engine/v2/internal/unicodepoint"
)

type avV2Cand struct {
	encoding string
	text     []byte
}

func avV2DecodeUTF16(b []byte) ([]byte, bool) {
	if len(b) < 4 || len(b)%2 != 0 {
		return nil, false
	}
	zeros, printable := 0, 0
	n := len(b) / 2
	for i := 0; i+1 < len(b); i += 2 {
		c := b[i]
		hi := b[i+1]
		if hi == 0 {
			zeros++
		}
		if c == '\n' || c == '\r' || c == '\t' || (c >= 0x20 && c < 0x7f) {
			printable++
		}
	}
	if zeros*4 < n || printable*4 < n*3 {
		return nil, false
	}
	units := make([]uint16, n)
	for i := 0; i < n; i++ {
		units[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	return []byte(string(unicodepoint.DecodeUTF16(units))), true
}

func avV2DecodeB64(raw []byte, preferUTF16 bool) ([]byte, bool) {
	s := strx.TrimSpace(string(raw))
	if len(s) < 8 || len(s) > 4<<20 {
		return nil, false
	}
	if m := len(s) % 4; m != 0 {
		s += strx.Repeat("=", 4-m)
	}
	dec, err := compat.Base64Decode(s)
	if err != nil {
		dec, err = compat.Base64DecodeRaw(strx.TrimRight(s, "="))
		if err != nil {
			return nil, false
		}
	}
	if dec16, ok := avV2DecodeUTF16(dec); ok && (preferUTF16 || len(dec16) > 0) {
		return dec16, true
	}
	return dec, true
}

func avV2DecodeHexEsc(s []byte) []byte {
	out := make([]byte, 0, len(s)/4)
	for i := 0; i+3 < len(s); i++ {
		if s[i] == '\\' && (s[i+1] == 'x' || s[i+1] == 'X') {
			if v, err := strconvx.ParseUint(string(s[i+2:i+4]), 16, 8); err == nil {
				out = append(out, byte(v))
				i += 3
			}
		}
	}
	return out
}

func avV2DecodePct(s []byte) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '%' || i+2 >= len(s) {
			out = append(out, s[i])
			continue
		}
		if s[i+1] == 'u' && i+5 < len(s) {
			if v, err := strconvx.ParseUint(string(s[i+2:i+6]), 16, 32); err == nil {
				out = unicodepoint.AppendRune(out, rune(v))
				i += 5
				continue
			}
		}
		if v, err := strconvx.ParseUint(string(s[i+1:i+3]), 16, 8); err == nil {
			out = append(out, byte(v))
			i += 2
			continue
		}
		out = append(out, s[i])
	}
	return out
}

func avV2DecodeChr(seq []byte) []byte {
	out := make([]byte, 0, 64)
	count := 0
	for pos := 0; pos < len(seq) && count < 256; {
		end, st, te, ok := avV2ParseChrTokenAt(seq, pos)
		if !ok {
			pos++
			continue
		}
		pos = end
		count++
		tok := strx.ToLower(string(seq[st:te]))
		var v int64
		var err error
		if strx.HasPrefix(tok, "&h") {
			v, err = strconvx.ParseInt(tok[2:], 16, 32)
		} else if strx.HasPrefix(tok, "h") {
			v, err = strconvx.ParseInt(tok[1:], 16, 32)
		} else {
			v, err = strconvx.ParseInt(tok, 10, 32)
		}
		if err != nil || v < 0 || v > 0x10ffff {
			continue
		}
		if v <= 255 {
			out = append(out, byte(v))
		} else {
			out = unicodepoint.AppendRune(out, rune(v))
		}
	}
	return out
}

func avV2DecodeFromCharDigits(s []byte) []byte {
	var b []byte
	count := 0
	for i := 0; i < len(s) && count < 4096; {
		if !avIsDigitByte(s[i]) {
			i++
			continue
		}
		j := i
		for j < len(s) && avIsDigitByte(s[j]) {
			j++
		}
		count++
		v, err := strconvx.Atoi(string(s[i:j]))
		i = j
		if err != nil || v > 0x10ffff {
			continue
		}
		if v <= 255 {
			b = append(b, byte(v))
		} else {
			b = unicodepoint.AppendRune(b, rune(v))
		}
	}
	return b
}

func avV2ExtractCandidates(data []byte, lang string, flags []bool) []avV2Cand {
	var out []avV2Cand
	addBytes := func(enc string, dec []byte) {
		if len(out) < 24 && avV2StageAllowed(dec) {
			out = append(out, avV2Cand{encoding: enc, text: dec})
		}
	}
	addB64 := func(enc string, raw []byte, prefer16 bool) {
		if len(out) >= 24 {
			return
		}
		if dec, ok := avV2DecodeB64(raw, prefer16); ok {
			addBytes(enc, dec)
		}
	}
	if flags[siEnc] {
		for _, m := range avV2FindPSEnc(data, 8) {
			addB64("base64-utf16le", m, true)
		}
	}
	if flags[siFrom64] {
		for _, m := range avV2FindFromB64(data, 8) {
			addB64("base64", m, false)
		}
	}
	if flags[siBase64] || flags[siAtob] || flags[siUnescape] || flags[siExec] || flags[siFrom64] {
		ms := avV2FindB64Blobs(data, avV2MaxBlobs)
		for _, m := range ms {
			if len(out) >= 20 {
				break
			}
			tok := data[m[0]:m[1]]
			if len(tok) > (avV2MaxStageBytes*4/3)+8 {
				tok = tok[:(avV2MaxStageBytes*4/3)+8]
			}
			addB64("base64", tok, false)
		}
	}
	if flags[siFromChar] {
		for _, m := range avV2FindFromChar(data, 8) {
			addBytes("fromCharCode", avV2DecodeFromCharDigits(m))
		}
	}
	if flags[siUnescape] || flags[siExec] || flags[siAtob] || flags[siBase64] {
		for _, m := range avV2FindHexEsc(data, 8) {
			addBytes("hex-escape", avV2DecodeHexEsc(data[m[0]:m[1]]))
		}
		for _, m := range avV2FindPctEsc(data, 8) {
			addBytes("percent-escape", avV2DecodePct(data[m[0]:m[1]]))
		}
	}
	if flags[siChr] {
		for _, m := range avV2FindChrSeq(data, 8) {
			addBytes("chr", avV2DecodeChr(data[m[0]:m[1]]))
		}
	}
	if flags[siStrRev] {
		for _, m := range avV2FindStrRev(data, 8) {
			rev := append([]byte(nil), m...)
			for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
				rev[i], rev[j] = rev[j], rev[i]
			}
			addBytes("strreverse", rev)
		}
	}
	return out
}

func anyBool(flags []bool) bool {
	for _, f := range flags {
		if f {
			return true
		}
	}
	return false
}

func avV2ExtractStages(b []byte, lang string, flags []bool) ([]avV2Stage, int, int, bool) {
	type item struct {
		data  []byte
		depth int
	}
	queue := []item{{data: b, depth: 0}}
	seen := map[[32]byte]bool{}
	var stages []avV2Stage
	total := 0
	truncated := false
	for qi := 0; qi < len(queue) && qi <= avV2MaxBlobs; qi++ {
		it := queue[qi]
		if it.depth >= avV2MaxStages {
			continue
		}
		stageFlags := flags
		if it.depth > 0 {
			if stageFlags, _ = avV2ScriptIndicators(it.data); !anyBool(stageFlags) {
				stageFlags = flags
			}
		}
		cands := avV2ExtractCandidates(it.data, lang, stageFlags)
		if len(cands) >= 24 {
			truncated = true
		}
		for _, c := range cands {
			if len(stages) >= avV2MaxBlobs {
				truncated = true
				break
			}
			if total+len(c.text) > avV2MaxDecodedTotal {
				truncated = true
				break
			}
			h := compat.SHA256Sum(c.text)
			if seen[h] {
				continue
			}
			seen[h] = true
			depth := it.depth + 1
			stages = append(stages, avV2Stage{encoding: c.encoding, text: c.text, depth: depth})
			total += len(c.text)
			if depth < avV2MaxStages {
				queue = append(queue, item{data: c.text, depth: depth})
			}
		}
	}
	return stages, len(stages), total, truncated
}
