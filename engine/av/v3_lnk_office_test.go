package av

import (
	"archive/zip"
	"bytes"
	"testing"
)

func v3TestLNK(cmd string) []byte {
	b := make([]byte, 0x4c)
	b[0] = 0x4c
	copy(b[4:20], avLNKCLSID[:])
	return append(b, []byte(cmd)...)
}

func v3TestDocmDDE() []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<w:document><w:instrText>DDEAUTO c:\windows\system32\cmd.exe "/k calc"</w:instrText></w:document>`))
	_ = zw.Close()
	return buf.Bytes()
}

func TestV3LNKAndOfficeDDE(t *testing.T) {
	r := avScanBytes(t, "evil.lnk", v3TestLNK("powershell.exe -enc AAAA /c C:\\Users\\Public\\run.exe"), nil)
	if len(r.Files) != 1 || r.Files[0].Analysis == nil || r.Files[0].Analysis.V3 == nil || r.Files[0].Analysis.V3.LNK == nil || !r.Files[0].Analysis.V3.LNK.Valid {
		t.Fatalf("LNK analysis missing: %+v", r.Files[0].Analysis)
	}
	if !hasFinding(r, "LNK_SUSPICIOUS_COMMAND", "evil.lnk", "powershell") || r.State != "review" {
		t.Fatalf("LNK finding missing: state=%s findings=%+v", r.State, r.Findings)
	}
	rb := avScanBytes(t, "benign.lnk", v3TestLNK("notepad.exe C:\\notes.txt"), nil)
	if rb.State != "clear" || len(rb.Findings) != 0 || rb.Files[0].Analysis == nil || rb.Files[0].Analysis.V3 == nil || rb.Files[0].Analysis.V3.LNK == nil || len(rb.Files[0].Analysis.V3.LNK.Signals) != 0 {
		t.Fatalf("benign LNK false positive: state=%s findings=%+v", rb.State, rb.Findings)
	}
	rd := avScanBytes(t, "dde.docm", v3TestDocmDDE(), nil)
	if len(rd.Files) == 0 || rd.Files[0].Analysis == nil || rd.Files[0].Analysis.Office == nil || !avV2HasSignal(rd.Files[0].Analysis.Office.Signals, "dde") {
		t.Fatalf("DDE analysis missing: %+v", rd.Files[0].Analysis)
	}
	if !hasFinding(rd, "OFFICE_DDE_EXECUTION", "dde.docm", "DDE/DDEAUTO") || rd.State != "blocked" {
		t.Fatalf("DDE finding missing: state=%s findings=%+v", rd.State, rd.Findings)
	}
}
