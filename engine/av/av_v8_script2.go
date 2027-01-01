package av

func avV8AnalyzeScript2(a *avRun, name, lang string, b []byte) {
	low := avV6Lower(b)
	n := 0
	for _, p := range []string{"login data", "local state", "web data", "cookies", "logins.json", "key4.db", "places.sqlite", "wallet.dat", "metamask"} {
		if avV5Any(low, p) {
			n++
		}
	}
	if n >= 3 && avV5Any(low, "copy-item", "move-item", "compress-archive", "invoke-restmethod", "upload", "zip", "tar ") {
		a.addWithMeta("high", "BROWSER_MULTI_STEAL", name, "Script collects multiple browser credential/wallet stores for exfiltration", "malware", 50, avFindingMeta{Confidence: "high", Tags: []string{"v8", "script", "stealer", "browser"}})
	}
	if avV5Any(low, "getclipboarddata", "get-clipboard", "clipboard") &&
		avV5Any(low, "setclipboarddata", "set-clipboard") &&
		avV5Any(low, "getasynckeystate", "setwindowshookex", "keylog", "wallet", "bitcoin", "ethereum", "metamask") {
		a.addWithMeta("high", "CLIPBOARD_KEYLOG_CHAIN", name, "Script combines clipboard manipulation with keylogging or wallet targeting", "malware", 45, avFindingMeta{Confidence: "medium", Tags: []string{"v8", "script", "stealer", "clipboard"}})
	}
}
