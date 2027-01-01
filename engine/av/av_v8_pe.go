package av

func avV8AnalyzePE(a *avRun, name string, b []byte) {
	low := avV6Lower(b)
	if avV5Any(low, "set-mppreference", "add-mppreference", "windefend", "disablespyware") &&
		avV5Any(low, "disable", "exclusion", "advfirewall") {
		a.addWithMeta("high", "PE_DEFENDER_TAMPER", name, "PE disables antivirus or firewall protections", "malware", 50, avFindingMeta{Confidence: "high", Tags: []string{"v8", "pe", "evasion", "defender"}})
	}
	if avV5Any(low, "fodhelper", "computerdefaults", "sdclt", "eventvwr") &&
		avV5Any(low, "ms-settings", "shell\\open\\command", "delegateexecute") {
		a.addWithMeta("high", "PE_UAC_BYPASS", name, "PE contains auto-elevated registry UAC bypass markers", "malware", 45, avFindingMeta{Confidence: "high", Tags: []string{"v8", "pe", "evasion", "uac"}})
	}
	if avV5Any(low, "api.telegram.org/bot") && avV5Any(low, "senddocument", "sendmessage", "sendphoto") &&
		avV5Any(low, "login data", "local state", "cookies", "wallet.dat", "clipboard") {
		a.addWithMeta("high", "PE_TELEGRAM_EXFIL", name, "PE exfiltrates browser or wallet data via Telegram bot API", "malware", 50, avFindingMeta{Confidence: "high", Tags: []string{"v8", "pe", "stealer", "telegram"}})
	}
	if avV5Any(low, "getclipboarddata", "get-clipboard") && avV5Any(low, "setclipboarddata", "set-clipboard") &&
		avV5Any(low, "getasynckeystate", "setwindowshookex", "login data", "wallet.dat") {
		a.addWithMeta("high", "PE_CLIPBOARD_KEYLOG", name, "PE combines clipboard access with keylogging or credential targeting", "malware", 45, avFindingMeta{Confidence: "medium", Tags: []string{"v8", "pe", "stealer", "clipboard"}})
	}
}
