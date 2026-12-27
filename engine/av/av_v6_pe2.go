package av

func avV6AnalyzePE2(a *avRun, name string, b []byte) {
	low := avV6Lower(b)
	if avV5Any(low, "vssadmin delete shadows", "wbadmin delete catalog", "wmic shadowcopy delete", "delete shadows") &&
		avV5Any(low, "wevtutil cl", "cipher /w", "bcdedit /set recoveryenabled no", "recoveryenabled no", ".locked", "ransom note") {
		a.addWithMeta("high", "PE_WIPER_CHAIN", name, "PE contains wiper/ransomware behavior chain (shadow copy/backup destruction plus recovery/ransom markers)", "malware", 55, avFindingMeta{Confidence: "high", Tags: []string{"v6", "pe", "wiper", "ransomware"}})
	}
	if avV5Any(low, "login data", "cookies.sqlite", "web data", "key4.db", "logins.json") &&
		avV5Any(low, "discord.com/api/webhooks", "api.telegram.org/bot", "compress-archive", "upload") {
		a.addWithMeta("high", "PE_STEALER_CHAIN", name, "PE contains browser credential store access plus exfiltration markers", "malware", 50, avFindingMeta{Confidence: "medium", Tags: []string{"v6", "pe", "stealer", "credential"}})
	}
	if avV5Any(low, "confuserex", "confuser.core", "confuser", "dotfuscator", "eziriz reactor") {
		a.addWithMeta("medium", "PE_DOTNET_OBFUSCATOR", name, "PE contains .NET obfuscator markers", "review", 30, avFindingMeta{Confidence: "medium", Tags: []string{"v6", "pe", "dotnet", "obfuscator"}})
	}
	if avV5Any(low, "loadlibrary", "loadlibrarya", "loadlibraryw") &&
		avV5Any(low, "appdata\\local\\temp", "appdata\\local\\temp\\") &&
		avV5Any(low, ".dll") {
		a.addWithMeta("medium", "PE_DLL_SIDELOAD_CHAIN", name, "PE loads DLL from user-writable AppData\\Local\\Temp path", "review", 40, avFindingMeta{Confidence: "medium", Tags: []string{"v6", "pe", "sideload"}})
	}
}
