package av

import "engine/v2/internal/fmtx"

// avV3Analysis holds additive v3 static-analysis metadata. It never changes
// the meaning of existing v2 fields; rule findings reference it via signals.
type avV3Analysis struct {
	MaxWindowEntropy float64        `json:"max_window_entropy,omitempty"`
	HighEntropyRatio float64        `json:"high_entropy_ratio,omitempty"`
	LNK              *avLNKAnalysis `json:"lnk,omitempty"`
	Indicators       []string       `json:"indicators,omitempty"`
}

type avLNKAnalysis struct {
	Valid            bool     `json:"valid,omitempty"`
	PrintableStrings int      `json:"printable_strings,omitempty"`
	Signals          []string `json:"signals,omitempty"`
}

func avV3Ensure(an *avFileAnalysis) *avV3Analysis {
	if an == nil {
		return nil
	}
	if an.V3 == nil {
		an.V3 = &avV3Analysis{}
	}
	return an.V3
}

// avV3EntropyWindows samples up to 256 evenly spaced 4 KiB windows of the
// analysed sample to estimate peak/high-entropy concentration.
func avV3EntropyWindows(b []byte) (maxEnt, highRatio float64) {
	const win = 4096
	if len(b) < win {
		return 0, 0
	}
	nWin := len(b) / win
	step := 1
	if nWin > 256 {
		step = nWin / 256
	}
	count, high := 0, 0
	for idx := 0; idx < nWin; idx += step {
		off := idx * win
		e := avShannonEntropy(b[off : off+win])
		if e > maxEnt {
			maxEnt = e
		}
		if e >= 7.2 {
			high++
		}
		count++
	}
	if count > 0 {
		highRatio = float64(high) / float64(count)
	}
	return maxEnt, highRatio
}

// avV3Profile aggregates detector signals into an additive structural profile.
func avV3Profile(an *avFileAnalysis) {
	if an == nil {
		return
	}
	v3 := avV3Ensure(an)
	if v3 == nil {
		return
	}
	var inds []string
	if an.PE != nil {
		for _, s := range an.PE.Signals {
			inds = append(inds, "pe:"+s)
		}
	}
	if an.ELF != nil {
		for _, s := range an.ELF.Signals {
			inds = append(inds, "elf:"+s)
		}
	}
	if an.PDF != nil {
		for _, s := range an.PDF.Signals {
			inds = append(inds, "pdf:"+s)
		}
	}
	if an.Office != nil {
		for _, s := range an.Office.Signals {
			inds = append(inds, "office:"+s)
		}
	}
	if an.Scripts != nil && an.Scripts.Stages > 0 {
		inds = append(inds, fmtx.Sprintf("scripts:stages=%d", an.Scripts.Stages))
	}
	v3.Indicators = avUniqueStrings(inds)
}
