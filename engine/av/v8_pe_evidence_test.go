package av

import "testing"

func TestV8PEEvidenceFields(t *testing.T) {
	pe := append(v2TestPE(), []byte("Set-MpPreference -DisableRealtimeMonitoring $true windefend")...)
	pe = append(pe, []byte("fodhelper.exe HKCU:\\Software\\Classes\\ms-settings\\shell\\open\\command DelegateExecute")...)
	pe = append(pe, []byte("MiniDumpWriteDump lsass")...)
	r := avScanBytes(t, "evil.exe", pe, nil)
	for _, rule := range []string{"PE_DEFENDER_TAMPER", "PE_UAC_BYPASS", "PE_CREDENTIAL_DUMP"} {
		found := false
		for _, f := range r.Findings {
			if f.Rule == rule {
				found = true
				if f.RuleID == "" || len(f.Evidence) == 0 || f.Snippet == "" {
					t.Fatalf("%s missing evidence fields: %+v", rule, f)
				}
			}
		}
		if !found {
			t.Fatalf("missing %s in %+v", rule, r.Findings)
		}
	}
}
