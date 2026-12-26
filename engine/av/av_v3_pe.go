package av

import (
	"engine/internal/pefmt"
	"engine/internal/strx"
)

var avV3SuspiciousAPIs = []string{
	"urldownloadtofile", "winexec", "shellexecute", "createremotethread",
	"virtualallocex", "writeprocessmemory", "isdebuggerpresent",
	"checkremotedebuggerpresent", "ntunmapviewofsection", "setwindowshookex",
	"internetopenurl", "internetreadfile", "httpopenrequest", "wsastartup",
	"cryptencrypt", "regcreatekeyex",
}

func avV3PEOverlappingSections(f *pefmt.File) bool {
	if f == nil {
		return false
	}
	for i := 0; i < len(f.Sections); i++ {
		a := f.Sections[i]
		if a.Size == 0 {
			continue
		}
		aOff, aEnd := uint64(a.Offset), uint64(a.Offset)+uint64(a.Size)
		for j := i + 1; j < len(f.Sections); j++ {
			b := f.Sections[j]
			if b.Size == 0 {
				continue
			}
			bOff, bEnd := uint64(b.Offset), uint64(b.Offset)+uint64(b.Size)
			if aOff < bEnd && bOff < aEnd {
				return true
			}
		}
	}
	return false
}

func avV3PESuspiciousImports(symbols []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, sym := range symbols {
		low := strx.ToLower(sym)
		for _, api := range avV3SuspiciousAPIs {
			if strx.Contains(low, api) && !seen[api] {
				seen[api] = true
				out = append(out, api)
			}
		}
	}
	return out
}
