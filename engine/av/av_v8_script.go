package av

func avV8AnalyzeScript(a *avRun, name, lang string, b []byte) {
	low := avV6Lower(b)
	if avV5Any(low, "windefend", "disablespyware", "sc stop windefend", "stop-service windefend") ||
		(avV5Any(low, "set-mppreference", "add-mppreference") && avV5Any(low, "disable", "exclusion") && !avV5Any(low, "$false")) {
		a.addWithMeta("high", "DEFENDER_TAMPER", name, "Script disables or weakens antivirus/firewall protection", "malware", 50, avFindingMeta{Confidence: "high", Tags: []string{"v8", "script", "evasion", "defender"}})
	}
	if avV5Any(low, "fodhelper", "computerdefaults", "sdclt", "eventvwr", "wsreset") &&
		avV5Any(low, "hkcu:", "hkey_current_user") &&
		avV5Any(low, "shell\\open\\command", "ms-settings", "delegateexecute") {
		a.addWithMeta("high", "UAC_BYPASS_CHAIN", name, "Script modifies auto-elevated Windows registry keys for UAC bypass", "malware", 45, avFindingMeta{Confidence: "high", Tags: []string{"v8", "script", "evasion", "uac"}})
	}
	if avV5Any(low, "api.telegram.org/bot") &&
		avV5Any(low, "senddocument", "sendmessage", "sendphoto", "getupdates") &&
		avV5Any(low, "login data", "cookies", "local state", "password", "clipboard", "screenshot", "compress-archive", "zip") {
		a.addWithMeta("high", "TELEGRAM_BOT_EXFIL", name, "Script exfiltrates collected data via Telegram bot API", "malware", 50, avFindingMeta{Confidence: "high", Tags: []string{"v8", "script", "stealer", "telegram"}})
	}
}
