package av

// avV6AnalyzeScript adds v6 high-signal script chain detection.
func avV6AnalyzeScript(a *avRun, name, lang string, b []byte) {
	if len(b) == 0 {
		return
	}
	if len(b) > 4<<20 {
		b = b[:4<<20]
	}
	low := make([]byte, len(b))
	for i, c := range b {
		low[i] = avLowerByte(c)
	}
	if avV5Any(low, "etweventwrite") && avV5Any(low, "virtualprotect", "patch", "ntdll") ||
		avV5Any(low, "complus_etwenabled=0") || avV5Any(low, "complus_etwenabled", "0") && avV5Any(low, "powershell", "scriptblock") {
		a.addWithMeta("high", "POWERSHELL_ETW_BYPASS", name,
			"PowerShell/script ETW bypass indicators", "malware", 50,
			avFindingMeta{Confidence: "medium", Tags: []string{"v6", "script", "etw", "defense-evasion"}})
	}
	if (lang == "javascript" || lang == "vbscript") &&
		avV5Any(low, "wscript.shell", "shell.application") &&
		avV5Any(low, "http://", "https://") &&
		avV5Any(low, "run", "exec", "createobject") {
		a.addWithMeta("high", "SCRIPT_HTA_DOWNLOAD_EXEC", name,
			"HTA/JS/VBS script downloads and executes remote payload", "malware", 50,
			avFindingMeta{Confidence: "medium", Tags: []string{"v6", "script", "hta", "downloader"}})
	}
	if avV5Any(low, "discord.com/api/webhooks", "discordapp.com/api/webhooks") &&
		avV5Any(low, "compress-archive", "zip", "upload", "cookies", "login data", "readallbytes") {
		a.addWithMeta("high", "STEALER_WEBHOOK_EXFIL", name,
			"credential/file exfiltration via Discord webhook", "malware", 50,
			avFindingMeta{Confidence: "high", Tags: []string{"v6", "script", "stealer", "exfil"}})
	}
}
