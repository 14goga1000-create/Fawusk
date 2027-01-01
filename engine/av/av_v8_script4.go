package av

func avV8AnalyzeScript4(a *avRun, name, lang string, b []byte) {
	low := avV6Lower(b)
	if avV5Any(low, "crontab", "/etc/cron", "/etc/rc.local", "/etc/systemd/system", "~/.bashrc", ".profile") &&
		avV5Any(low, "curl ", "wget ", "base64 -d", "chmod +x", "python -c", "nc ") {
		a.addWithMeta("high", "LINUX_PERSIST_DOWNLOAD", name, "Script installs downloader/exec into cron, profile or systemd persistence", "malware", 45, avFindingMeta{Confidence: "high", Tags: []string{"v8", "script", "linux", "persistence"}})
	}
}
