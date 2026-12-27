package av

import "engine/v2/internal/pefmt"

func avV4InspectSections(in *avV3PEInspectInfo, f *pefmt.File, size int) {
	for _, s := range f.Sections {
		if s.Size > 0 {
			end := uint64(s.Offset) + uint64(s.Size)
			if end > uint64(size) {
				in.SectionOOB = true
				in.addSig("section_out_of_bounds")
				in.addAnom("section_raw_out_of_bounds")
			}
		}
		if s.Size == 0 && s.VirtualSize > 0 && s.Characteristics&0x20000000 != 0 {
			in.VirtualOnlyExec = true
			in.addSig("virtual_only_exec_section")
		}
	}
}

func avV3PEInspect(f *pefmt.File, b []byte) *avV3PEInspectInfo {
	in := &avV3PEInspectInfo{}
	if f == nil {
		return in
	}
	avV4InspectResources(in, f, b)
	avV4InspectTLS(in, f, b)
	avV4InspectCert(in, f, b)
	avV4InspectCLR(in, f)
	avV4InspectSections(in, f, len(b))
	return in
}
