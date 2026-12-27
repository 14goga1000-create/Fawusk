package av

func avV6AnalyzeELF(a *avRun, name string, b []byte) {
	low := avV6Lower(b)
	if len(low) == 0 {
		return
	}
	if avV5Any(low, "/dev/tcp/", "nc -e", "ncat -e", "bash -i >&", "socat tcp:", "mkfifo /tmp/") {
		a.addWithMeta("high", "ELF_REVERSE_SHELL_CHAIN", name,
			"ELF payload contains reverse-shell indicators (/dev/tcp, nc -e, fifo/socat)",
			"malware", 55, avFindingMeta{Confidence: "medium", Stage: "payload", Tags: []string{"v6", "elf", "reverse-shell", "execution"}})
	}
	if avV5Any(low, "wget ", "curl ") && avV5Any(low, "| sh", "| bash", "-o - |", "sh -c", "bash -c") {
		a.addWithMeta("medium", "ELF_DOWNLOAD_EXEC_CHAIN", name,
			"ELF payload downloads remote content and executes via shell",
			"review", 40, avFindingMeta{Confidence: "medium", Stage: "payload", Tags: []string{"v6", "elf", "downloader", "shell"}})
	}
}

func avV6AnalyzeOffice(a *avRun, name string, b []byte) {
	low := avV6Lower(b)
	if len(low) == 0 {
		return
	}
	if avV5Any(low, "autoopen", "autoexec", "workbook_open", "document_open", "auto_open") &&
		avV5Any(low, "http://", "https://", "winhttp", "urldownloadtofile", "shell.application") {
		a.addWithMeta("medium", "OFFICE_URL_AUTOEXEC_CHAIN", name,
			"Office auto-exec macro/action references a remote or command URL target",
			"review", 40, avFindingMeta{Confidence: "medium", Stage: "macro", Tags: []string{"v6", "office", "macro", "url"}})
	}
}
