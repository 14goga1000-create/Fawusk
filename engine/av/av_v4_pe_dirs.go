package av

import "engine/v2/internal/pefmt"

func avV4InspectResources(in *avV3PEInspectInfo, f *pefmt.File, b []byte) {
	dd := avV3PEDir(f, 2)
	if dd.RVA == 0 || dd.Size < 4096 {
		return
	}
	off, ok := avV4RVAOff(f, dd.RVA)
	if !ok || off >= len(b) {
		return
	}
	n := int64(dd.Size)
	if int64(off)+n > int64(len(b)) {
		n = int64(len(b)) - int64(off)
	}
	if n > 4<<20 {
		n = 4 << 20
	}
	if n < 4096 {
		return
	}
	ent := avShannonEntropy(b[off : off+int(n)])
	in.ResourceEntropy = ent
	if ent >= 7.2 {
		in.ResourceHigh = true
		in.addSig("resource_high_entropy")
	}
}

func avV4InspectTLS(in *avV3PEInspectInfo, f *pefmt.File, b []byte) {
	dd := avV3PEDir(f, 10)
	if dd.RVA == 0 || dd.Size < 24 {
		return
	}
	in.TLS = true
	in.addSig("tls_directory")
	off, ok := avV4RVAOff(f, dd.RVA)
	if !ok || off < 0 || off+24 > len(b) {
		in.addAnom("tls_directory_out_of_bounds")
		return
	}
	ptrOff := 12
	if _, is64 := f.OptionalHeader.(*pefmt.OptionalHeader64); is64 {
		if off+40 > len(b) {
			in.addAnom("tls_directory_out_of_bounds")
			return
		}
		ptrOff = 24
	}
	cbRVA := avV4LE32(b[off+ptrOff:])
	if cbRVA == 0 {
		return
	}
	cbOff, ok := avV4RVAOff(f, cbRVA)
	if !ok || cbOff < 0 || cbOff >= len(b) {
		in.addAnom("tls_callbacks_out_of_bounds")
		return
	}
	for i := 0; i < 16 && cbOff+4*i+4 <= len(b); i++ {
		if avV4LE32(b[cbOff+4*i:]) == 0 {
			break
		}
		in.TLSCallbacks++
	}
	if in.TLSCallbacks > 0 {
		in.addSig("tls_callbacks")
	}
}

func avV4InspectCert(in *avV3PEInspectInfo, f *pefmt.File, b []byte) {
	dd := avV3PEDir(f, 4)
	if dd.Size == 0 {
		return
	}
	in.Signed = true
	in.addSig("authenticode_table")
	off := int64(dd.RVA)
	size := int64(dd.Size)
	if size < 8 || off < 0 || off+size > int64(len(b)) {
		in.CertInvalid = true
		in.addSig("certificate_invalid")
		in.addAnom("certificate_table_out_of_bounds")
		return
	}
	for cur := int64(0); cur+8 <= size; {
		ent := int64(avV4LE32(b[off+cur:]))
		if ent < 8 || ent > size-cur {
			in.CertInvalid = true
			in.addSig("certificate_invalid")
			in.addAnom("certificate_entry_bounds")
			return
		}
		cur += (ent + 7) &^ 7
	}
}

func avV4InspectCLR(in *avV3PEInspectInfo, f *pefmt.File) {
	if dd := avV3PEDir(f, 14); dd.RVA != 0 && dd.Size > 0 {
		in.DotNet = true
		in.addSig("dotnet_clr")
	}
}
