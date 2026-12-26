package av

func avV41AnalyzeScript2(a *avRun, name, lang string, b []byte) {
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
	has := func(s string) bool { return avV41Has(low, s) }
	shadow := (has("vssadmin") && has("delete shadows")) || (has("wbadmin") && has("delete catalog")) || (has("wmic") && has("shadowcopy") && has("delete")) || (has("bcdedit") && has("recoveryenabled") && has("no"))
	second := has("wevtutil cl") || has("cipher /w") || has("icacls") && has("/grant") && has("everyone") || has(".locked") || has("encrypted_files") || has("ransom note")
	if shadow && second {
		a.addWithMeta("high", "RANSOMWARE_BEHAVIOR", name,
			lang+" script combines shadow copy/backup destruction with recovery inhibition or ransomware markers",
			"malware", 50, avFindingMeta{Confidence: "medium", Tags: []string{"v4.1", "script", "ransomware"}})
	}
	dl := has("invoke-webrequest") || has("downloadstring") || has("webclient") || has("start-bitstransfer") || has("bitsadmin") || has("iwr ") || has("curl ") || has("wget ")
	exec := has("iex ") || has("iex(") || has("invoke-expression") || has("start-process") || has("mshta") || has("rundll32") || has(" -enc")
	if dl && exec {
		a.addWithMeta("medium", "SCRIPT_DOWNLOAD_EXEC", name,
			lang+" script downloads remote content and invokes it in the same payload",
			"review", 35, avFindingMeta{Confidence: "medium", Tags: []string{"v4.1", "script", "downloader"}})
	}
}
