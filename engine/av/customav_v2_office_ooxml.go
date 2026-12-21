package av

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strings"
)

func avV2OfficeOOXML(ctx context.Context, b []byte, p *avOfficeAnalysis, embeddedPE *bool) bool {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return false
	}
	count := 0
	for _, f := range zr.File {
		if ctx != nil && ctx.Err() != nil {
			return false
		}
		if count >= 512 {
			p.Signals = avV2AddSignal(p.Signals, "entry_limit")
			break
		}
		count++
		if f.FileInfo().IsDir() {
			continue
		}
		lname := strings.ToLower(f.Name)
		isMacro := strings.HasSuffix(lname, "vbaproject.bin") || (strings.Contains(lname, "/vba") && strings.HasSuffix(lname, ".bin")) || strings.HasSuffix(lname, "vbadata.xml")
		isEmb := strings.Contains(lname, "/embeddings/") || strings.HasPrefix(lname, "embeddings/")
		isAX := strings.Contains(lname, "/activex/") || strings.HasPrefix(lname, "activex/")
		isRels := strings.HasSuffix(lname, ".rels")
		if !isMacro && !isEmb && !isAX && !isRels {
			continue
		}
		if isAX {
			p.ActiveX = true
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(rc, 2<<20))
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
			ld := bytes.ToLower(data)
			p.ExternalTargets += bytes.Count(ld, []byte("targetmode=\"external\"")) + bytes.Count(ld, []byte("targetmode='external'"))
		}
	}
	return true
}
