package av

import (
	"engine/v2/av/internal/compat"
	"engine/v2/internal/bytex"
	"engine/v2/internal/contextx"
	"engine/v2/internal/iox"
	"engine/v2/internal/strx"
)

func avV2OfficeOOXML(ctx contextx.Context, b []byte, p *avOfficeAnalysis, embeddedPE *bool) bool {
	zr, err := compat.OpenZip(iox.NewReader(b), int64(len(b)))
	if err != nil {
		return false
	}
	count := 0
	for _, f := range zr.Files() {
		if ctx != nil && ctx.Err() != nil {
			return false
		}
		if count >= 512 {
			p.Signals = avV2AddSignal(p.Signals, "entry_limit")
			break
		}
		count++
		if f.IsDir() {
			continue
		}
		lname := strx.ToLower(f.Name)
		isMacro := strx.HasSuffix(lname, "vbaproject.bin") || (strx.Contains(lname, "/vba") && strx.HasSuffix(lname, ".bin")) || strx.HasSuffix(lname, "vbadata.xml")
		isEmb := strx.Contains(lname, "/embeddings/") || strx.HasPrefix(lname, "embeddings/")
		isAX := strx.Contains(lname, "/activex/") || strx.HasPrefix(lname, "activex/")
		isRels := strx.HasSuffix(lname, ".rels")
		isDocXML := strx.HasSuffix(lname, ".xml") && (strx.Contains(lname, "document") || strx.Contains(lname, "header") || strx.Contains(lname, "footer") || strx.Contains(lname, "sheet"))
		if !isMacro && !isEmb && !isAX && !isRels && !isDocXML {
			continue
		}
		if isAX {
			p.ActiveX = true
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, _ := iox.ReadAll(iox.LimitReader(rc, 2<<20))
		rc.Close()
		if isMacro {
			p.Macros = true
			auto, calls := avV2OfficeScanMacro(data)
			if ca, cc := avV2CFBScanMacros(ctx, data); ca || len(cc) > 0 {
				auto = auto || ca
				calls = append(calls, cc...)
			}
			if auto {
				p.AutoExec = true
			}
			p.SuspiciousCalls = avUniqueStrings(append(p.SuspiciousCalls, calls...))
		}
		if isEmb {
			p.EmbeddedObjects++
			if avV2PEHeader(data) {
				*embeddedPE = true
			}
		}
		if isRels {
			ld := bytex.ToLower(data)
			p.ExternalTargets += bytex.Count(ld, []byte("targetmode=\"external\"")) + bytex.Count(ld, []byte("targetmode='external'"))
		}
		if isDocXML && (avV2ContainsFold(data, "ddeauto") || avV2ContainsFold(data, "ddelink")) {
			p.Signals = avAddSignal(p.Signals, "dde")
		}
	}
	return true
}
