package av

import "engine/v2/internal/bytex"

func avV41Has(low []byte, s string) bool { return bytex.Contains(low, []byte(s)) }

func avV41AnalyzeScript(a *avRun, name, lang string, b []byte) {
	if a == nil || len(b) == 0 {
		return
	}
	if len(b) > 4<<20 {
		b = b[:4<<20]
	}
	low := make([]byte, len(b))
	for i, c := range b {
		low[i] = avLowerByte(c)
	}
	if avV41Has(low, "amsi") {
		if avV41Has(low, "amsiinitfailed") || avV41Has(low, "amsiutils") ||
			avV41Has(low, "amsiscanbuffer") ||
			(avV41Has(low, "amsi.dll") && (avV41Has(low, "setvalue") || avV41Has(low, "bypass") || avV41Has(low, "virtualprotect") || avV41Has(low, "patch"))) {
			a.addWithMeta("high", "POWERSHELL_AMSI_BYPASS", name,
				lang+" script contains AMSI bypass indicators",
				"malware", 50, avFindingMeta{Confidence: "high", Tags: []string{"v4.1", "script", "amsi", "defense-evasion"}})
		}
	}
	if avV41Has(low, "lsass") {
		if avV41Has(low, "comsvcs") || avV41Has(low, "minidump") || avV41Has(low, "procdump") ||
			avV41Has(low, "sekurlsa") || avV41Has(low, "mimikatz") || avV41Has(low, "lsass.dmp") {
			a.addWithMeta("high", "CREDENTIAL_ACCESS_LSASS", name,
				lang+" script contains LSASS credential dumping indicators",
				"malware", 50, avFindingMeta{Confidence: "high", Tags: []string{"v4.1", "script", "credential-access"}})
		}
	}
	if avV41Has(low, "ntds.dit") && (avV41Has(low, "vssadmin") || avV41Has(low, "ntdsutil") || avV41Has(low, "esentutl")) {
		a.addWithMeta("high", "CREDENTIAL_ACCESS_NTDS", name,
			lang+" script attempts Active Directory database extraction",
			"malware", 50, avFindingMeta{Confidence: "high", Tags: []string{"v4.1", "script", "credential-access"}})
	}
}
