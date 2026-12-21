package av

import (
	"archive/zip"
	"bytes"
	"context"
	"testing"
)

func v2TestDocmCFB() []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/vbaProject.bin")
	_, _ = w.Write(v2TestCFB("Sub AutoOpen()\nShell \"powershell -enc AAAA\"\nEnd Sub\n"))
	_ = zw.Close()
	return buf.Bytes()
}

func TestV2Iter3CFBAndOVBAMacros(t *testing.T) {
	cfb := v2TestCFB("Sub AutoOpen()\nShell \"powershell -enc AAAA\"\nEnd Sub\n")
	auto, calls := avV2CFBScanMacros(context.Background(), cfb)
	if !auto || len(calls) == 0 {
		t.Fatalf("CFB/OVBA scan: auto=%v calls=%v", auto, calls)
	}
	r := avScanBytes(t, "vba.docm", v2TestDocmCFB(), nil)
	if len(r.Files) == 0 || r.Files[0].Analysis == nil || r.Files[0].Analysis.Office == nil || r.Files[0].Analysis.Office.Kind != "ooxml" || !r.Files[0].Analysis.Office.Macros || !r.Files[0].Analysis.Office.AutoExec {
		t.Fatalf("OOXML CFB/OVBA analysis missing: %+v", r.Files)
	}
	if !hasFinding(r, "OFFICE_MACRO_AUTOEXEC", "vba.docm", "auto-exec") || !(r.State == "blocked") {
		t.Fatalf("OOXML CFB/OVBA finding missing: %+v", r.Findings)
	}
	ro := avScanBytes(t, "legacy.doc", cfb, nil)
	if len(ro.Files) == 0 || ro.Files[0].Analysis == nil || ro.Files[0].Analysis.Office == nil || ro.Files[0].Analysis.Office.Kind != "ole" || !ro.Files[0].Analysis.Office.AutoExec {
		t.Fatalf("OLE CFB/OVBA analysis missing: %+v", ro.Files)
	}
	if !hasFinding(ro, "OFFICE_MACRO_AUTOEXEC", "legacy.doc", "auto-exec") || !(ro.State == "blocked") {
		t.Fatalf("OLE CFB/OVBA finding missing: %+v", ro.Findings)
	}
}
