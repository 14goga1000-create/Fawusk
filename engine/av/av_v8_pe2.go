package av

func avV8AnalyzePE2(a *avRun, name string, b []byte) {
	low := avV6Lower(b)
	if avV5Any(low, "getasynckeystate", "setwindowshookex") &&
		avV5Any(low, "getforegroundwindow", "getkeyname", "mapvirtualkey", "setwindowshookexa") {
		a.addWithMeta("high", "PE_KEYLOGGER_CHAIN", name, "PE combines keyboard state/hook APIs for keylogging", "malware", 45, avFindingMeta{Confidence: "high", Tags: []string{"v8", "pe", "keylogger"}})
	}
	if avV5Any(low, "minidumpwritedump") && avV5Any(low, "lsass", "sekurlsa", "wdigest", "samlib") {
		a.addWithMeta("high", "PE_CREDENTIAL_DUMP", name, "PE uses minidump against LSASS/SAM credential stores", "malware", 50, avFindingMeta{Confidence: "high", Tags: []string{"v8", "pe", "credential-dump"}})
	}
}
