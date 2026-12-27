package av

func avV6AnalyzeScript2(a *avRun, name, lang string, b []byte) {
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
	if avV5Any(low, "mshta", "rundll32", "regsvr32", "certutil", "bitsadmin", "wmic", "powershell", "pwsh", "cmd /c", "cmd.exe /c") &&
		avV5Any(low, "http://", "https://", "-enc", "encodedcommand", "scrobj.dll", "javascript:", "/transfer", "-urlcache") &&
		avV5Any(low, "start-process", "invoke-expression", "iex ", "createobject", "downloadstring", "urlcache", "/transfer", "regsvr32 /s", "mshta ") {
		a.addWithMeta("high", "SCRIPT_LOLBIN_CHAIN", name, "script chains LOLBin execution with remote or encoded payload", "malware", 45, avFindingMeta{Confidence: "high", Tags: []string{"v6", "script", "lolbin", "chain"}})
	}
	if avV5Any(low, "currentversion\\run", "currentversion\\runonce", "schtasks /create", "schtasks.exe /create", "new-scheduledtask", "register-scheduledtask") &&
		avV5Any(low, "powershell", "pwsh", "cmd.exe", "wscript", "mshta", "http://", "https://", ".exe") {
		a.addWithMeta("high", "SCRIPT_PERSISTENCE_CHAIN", name, "script installs persistence with executable or remote payload", "malware", 45, avFindingMeta{Confidence: "medium", Tags: []string{"v6", "script", "persistence"}})
	}
}
