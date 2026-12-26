package av

func avV5Any(low []byte, subs ...string) bool {
	for _, s := range subs {
		if avV41Has(low, s) {
			return true
		}
	}
	return false
}

func avV51AnalyzeScript(a *avRun, name, lang string, b []byte) {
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
	if avV5Any(low, "wscript.shell", "shell.application") && avV5Any(low, "run", "exec") && avV5Any(low, "http://", "https://", "powershell", "cmd.exe") {
		a.addWithMeta("high", "WSCRIPT_SHELL_EXEC", name,
			"WScript.Shell/ActiveX execution of remote or shell command", "malware", 50,
			avFindingMeta{Confidence: "high", Tags: []string{"v5", "script", "wscript"}})
	}
	if avV5Any(low, "login data", "logins.json", "cookies.sqlite", "web data", "key4.db") && avV5Any(low, "copy-item", "move-item", "sqlite", "steal", "dump") {
		a.addWithMeta("high", "CREDENTIAL_ACCESS_BROWSER", name,
			"browser credential/cookie store access", "malware", 45,
			avFindingMeta{Confidence: "medium", Tags: []string{"v5", "script", "credential"}})
	}
}
