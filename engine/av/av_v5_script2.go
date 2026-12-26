package av

func avV52AnalyzeScript(a *avRun, name, lang string, b []byte) {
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
	if avV5Any(low, "downloadstring", "downloadfile", "invoke-webrequest", "invoke-restmethod", "net.webclient", "iwr ", "start-bitstransfer", "certutil -urlcache", "bitsadmin", "/transfer") &&
		avV5Any(low, "frombase64string", "encodedcommand", "-enc", "iex", "invoke-expression", "start-process", "mshta", "rundll32") {
		a.addWithMeta("high", "POWERSHELL_DOWNLOAD_CRADLE", name,
			"PowerShell downlod cradle with obfuscation/execution indicators",
			"malware", 55, avFindingMeta{Confidence: "high", Tags: []string{"v5", "script", "downloader"}})
	}
	if avV5Any(low, "virtualalloc", "virtualprotect", "createremotethread", "writeprocessmemory", "ntunmapviewofsection", "rtlmovememory") &&
		avV5Any(low, "frombase64string", "-enc", "iex", "chr(", "fromcharcode", "unescape") {
		a.addWithMeta("high", "SCRIPT_INJECTION_APIS", name,
			"script combines injection/process-memory APIs with obfuscation",
			"malware", 50, avFindingMeta{Confidence: "medium", Tags: []string{"v5", "script", "injection"}})
	}
}
