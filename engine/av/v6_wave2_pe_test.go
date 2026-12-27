package av

import "testing"

func TestV6Wave2PEDetectors(t *testing.T) {
	pe := append(v2TestPE(), []byte(
		"OpenProcess VirtualAllocEx WriteProcessMemory CreateRemoteThread "+
			"IsDebuggerPresent CheckRemoteDebuggerPresent NtQueryInformationProcess "+
			"CurrentVersion\\Run schtasks /create powershell "+
			"vssadmin delete shadows bcdedit /set recoveryenabled no "+
			"Login Data cookies.sqlite discord.com/api/webhooks upload "+
			"ConfuserEx .NET Reactor "+
			"LoadLibraryA AppData\\Local\\Temp\\evil.dll")...)
	r := avScanBytes(t, "v6pe.exe", pe, nil)
	for _, rule := range []string{
		"PE_PROCESS_INJECTION_CHAIN", "PE_ANTI_DEBUG_CHAIN", "PE_PERSISTENCE_CHAIN",
		"PE_WIPER_CHAIN", "PE_STEALER_CHAIN", "PE_DOTNET_OBFUSCATOR", "PE_DLL_SIDELOAD_CHAIN",
	} {
		if !hasFinding(r, rule, "v6pe.exe", "") {
			t.Fatalf("missing %s: %+v", rule, r.Findings)
		}
	}
}

func TestV6Wave2PECleanNoFP(t *testing.T) {
	clean := []byte("Read the documentation about OpenProcess and VirtualAllocEx. " +
		"AutoOpen macro URLs are discussed here; no execution terms.")
	r := avScanBytes(t, "readme.txt", clean, nil)
	for _, rule := range []string{"PE_PROCESS_INJECTION_CHAIN", "PE_ANTI_DEBUG_CHAIN", "PE_PERSISTENCE_CHAIN",
		"PE_WIPER_CHAIN", "PE_STEALER_CHAIN", "PE_DOTNET_OBFUSCATOR", "PE_DLL_SIDELOAD_CHAIN",
		"ELF_REVERSE_SHELL_CHAIN", "ELF_DOWNLOAD_EXEC_CHAIN", "OFFICE_URL_AUTOEXEC_CHAIN"} {
		if hasFinding(r, rule, "readme.txt", "") {
			t.Fatalf("false positive %s: %+v", rule, r.Findings)
		}
	}
	cleanPE := avScanBytes(t, "benign.exe", v2TestPE(), nil)
	for _, rule := range []string{"PE_PROCESS_INJECTION_CHAIN", "PE_ANTI_DEBUG_CHAIN", "PE_PERSISTENCE_CHAIN",
		"PE_WIPER_CHAIN", "PE_STEALER_CHAIN", "PE_DOTNET_OBFUSCATOR", "PE_DLL_SIDELOAD_CHAIN"} {
		if hasFinding(cleanPE, rule, "benign.exe", "") {
			t.Fatalf("clean PE false positive %s: %+v", rule, cleanPE.Findings)
		}
	}
}
