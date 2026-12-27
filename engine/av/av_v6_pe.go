package av

func avV6Lower(b []byte) []byte {
	if len(b) > 4<<20 {
		b = b[:4<<20]
	}
	low := make([]byte, len(b))
	for i := 0; i < len(b); i++ {
		low[i] = avLowerByte(b[i])
	}
	return low
}

func avV6AnyN(low []byte, n int, subs ...string) bool {
	c := 0
	for _, s := range subs {
		if avV5Any(low, s) {
			c++
		}
	}
	return c >= n
}

func avV6AnalyzePE(a *avRun, name string, b []byte) {
	if a == nil || len(b) == 0 {
		return
	}
	low := avV6Lower(b)
	if avV5Any(low, "openprocess") && avV5Any(low, "virtualallocex") &&
		avV5Any(low, "writeprocessmemory") && avV5Any(low, "createremotethread") {
		a.addWithMeta("high", "PE_PROCESS_INJECTION_CHAIN", name,
			"PE imports classic process-injection chain (OpenProcess+VirtualAllocEx+WriteProcessMemory+CreateRemoteThread)",
			"malware", 55, avFindingMeta{Confidence: "high", Tags: []string{"v6", "pe", "injection"}})
	}
	if avV6AnyN(low, 3, "isdebuggerpresent", "checkremotedebuggerpresent", "ntqueryinformationprocess") {
		a.addWithMeta("medium", "PE_ANTI_DEBUG_CHAIN", name,
			"PE contains multiple anti-debug APIs/queries", "review", 35,
			avFindingMeta{Confidence: "medium", Tags: []string{"v6", "pe", "anti-debug"}})
	}
	if avV5Any(low, "currentversion\\run", "currentversion\\runonce", "schtasks /create", "new-scheduledtask") &&
		avV5Any(low, "powershell", "cmd.exe", "wscript", "mshta", ".exe") {
		a.addWithMeta("medium", "PE_PERSISTENCE_CHAIN", name,
			"PE contains persistence strings combined with execution indicators", "review", 40,
			avFindingMeta{Confidence: "medium", Tags: []string{"v6", "pe", "persistence"}})
	}
}
