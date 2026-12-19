package main

import (
	"archive/zip"
	"bytes"
	"testing"
)

func v2TestDocm(pe []byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name string, data []byte) {
		w, _ := zw.Create(name)
		_, _ = w.Write(data)
	}
	add("word/vbaProject.bin", []byte("Sub AutoOpen()\nShell \"powershell -enc AAAA\"\nEnd Sub\n"))
	add("word/_rels/document.xml.rels", []byte(`<Relationships><Relationship Target="http://203.0.113.5/x" TargetMode="External"/></Relationships>`))
	add("word/embeddings/oleObject1.bin", pe)
	_ = zw.Close()
	return buf.Bytes()
}
func TestV2OfficeParsers(t *testing.T) {
	r := avScanBytes(t, "doc.docm", v2TestDocm(v2TestPE()), nil)
	if len(r.Files) == 0 || r.Files[0].Analysis == nil || r.Files[0].Analysis.Office == nil {
		t.Fatalf("missing Office analysis: %+v", r.Files)
	}
	p := r.Files[0].Analysis.Office
	if p.Kind != "ooxml" || !p.Macros || !p.AutoExec || p.ExternalTargets < 1 || p.EmbeddedObjects < 1 {
		t.Fatalf("unexpected Office analysis: %+v", p)
	}
	if !hasFinding(r, "OFFICE_MACRO_AUTOEXEC", "doc.docm", "auto-exec") ||
		!hasFinding(r, "OFFICE_MACRO_EXTERNAL", "doc.docm", "external relationship") ||
		!hasFinding(r, "OFFICE_EMBEDDED_EXECUTABLE", "doc.docm", "PE header") || !r.blocked() {
		t.Fatalf("missing Office findings: %+v", r.Findings)
	}
	ole := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, []byte("VBA AutoOpen CreateObject WScript.Shell")...)
	ro := avScanBytes(t, "legacy.doc", ole, nil)
	if len(ro.Files) == 0 || ro.Files[0].Analysis == nil || ro.Files[0].Analysis.Office == nil || ro.Files[0].Analysis.Office.Kind != "ole" {
		t.Fatalf("missing OLE Office analysis: %+v", ro.Files)
	}
	if !hasFinding(ro, "OFFICE_MACRO_AUTOEXEC", "legacy.doc", "auto-exec") || !ro.blocked() {
		t.Fatalf("missing OLE autoexec finding: %+v", ro.Findings)
	}
}
