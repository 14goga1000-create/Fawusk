package av

import "engine/v2/internal/pefmt"

type avV3PEInspectInfo struct {
	ResourceEntropy float64
	TLS             bool
	TLSCallbacks    int
	Signed          bool
	DotNet          bool
	CertInvalid     bool
	ResourceHigh    bool
	SectionOOB      bool
	VirtualOnlyExec bool
	Signals         []string
	Anomalies       []string
}

func avV4AddStr(list []string, s string) []string {
	for _, v := range list {
		if v == s {
			return list
		}
	}
	return append(list, s)
}

func (in *avV3PEInspectInfo) addSig(s string) { in.Signals = avV4AddStr(in.Signals, s) }

func (in *avV3PEInspectInfo) addAnom(s string) { in.Anomalies = avV4AddStr(in.Anomalies, s) }

func avV4RVAOff(f *pefmt.File, rva uint32) (int, bool) {
	if f == nil {
		return 0, false
	}
	for _, s := range f.Sections {
		span := s.VirtualSize
		if s.Size > span {
			span = s.Size
		}
		if rva < s.VirtualAddress || rva-s.VirtualAddress >= span {
			continue
		}
		off := uint64(s.Offset) + uint64(rva-s.VirtualAddress)
		if off <= uint64(^uint(0)>>1) && int64(off) >= 0 {
			return int(off), true
		}
	}
	return 0, false
}

func avV4LE32(b []byte) uint32 {
	if len(b) < 4 {
		return 0
	}
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

func avV3PEDir(f *pefmt.File, i int) pefmt.DataDir {
	if f != nil && i >= 0 && i < len(f.DataDirs) {
		return f.DataDirs[i]
	}
	return pefmt.DataDir{}
}
