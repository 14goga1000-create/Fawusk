package av

func avV8AnalyzeScript3(a *avRun, name, lang string, b []byte) {
	low := avV6Lower(b)
	if avV5Any(low, "/dev/tcp/", "nc -e", "ncat -e", "bash -i", "socat tcp") &&
		avV5Any(low, "/bin/sh", "/bin/bash", "socket", "cmd.exe", "bash -i", "sh -i") {
		a.addWithMeta("high", "REVERSE_SHELL_CHAIN", name, "Script opens an interactive reverse shell", "malware", 45, avFindingMeta{Confidence: "high", Tags: []string{"v8", "script", "rat", "shell"}})
	}
	if avV5Any(low, "stratum+tcp://", "cryptonight") || (avV5Any(low, "xmrig", "minerd") && avV5Any(low, "--url", "-o ", "donate-level", "pool.")) {
		a.addWithMeta("high", "CRYPTOMINER_MARKER", name, "Script contains cryptominer or mining pool markers", "riskware", 35, avFindingMeta{Confidence: "medium", Tags: []string{"v8", "script", "miner"}})
	}
	if avV5Any(low, ".ssh/authorized_keys", "id_rsa", "id_ed25519") &&
		avV5Any(low, "cat ", "cp ", "curl ", "scp ", "base64 ", "echo ") {
		a.addWithMeta("high", "SSH_KEY_STEAL_OR_PERSIST", name, "Script reads or installs SSH keys/authorized_keys", "malware", 45, avFindingMeta{Confidence: "high", Tags: []string{"v8", "script", "credential", "ssh"}})
	}
}
