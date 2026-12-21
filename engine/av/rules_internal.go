package av

import (
	"bytes"
	"regexp"
)

type avCmdRule struct {
	terms []string
	any   []string
	all   []*regexp.Regexp
}

func avCmdRuleOf(terms, any []string, patterns ...string) avCmdRule {
	r := avCmdRule{terms: terms, any: any}
	for _, p := range patterns {
		r.all = append(r.all, regexp.MustCompile(p))
	}
	return r
}

func (r *avCmdRule) match(low []byte) (int, bool) {
	if len(r.all) == 0 {
		return 0, false
	}
	if len(r.any) > 0 {
		found := false
		for _, kw := range r.any {
			if bytes.Contains(low, []byte(kw)) {
				found = true
				break
			}
		}
		if !found {
			return 0, false
		}
	}
	pos := -1
	for _, re := range r.all {
		loc := re.FindIndex(low)
		if loc == nil {
			return 0, false
		}
		if pos < 0 || loc[0] < pos {
			pos = loc[0]
		}
	}
	return pos, true
}

var avHighBytes = []string{
	"powershell", "cmd.exe", "wscript.shell", "javascript", "openaction",
	"/embeddedfile", "discord.com/api/webhooks", "webhook", "eval(", "shell(",
}

var avPDFTerms = []string{
	"/javascript", "/js", "/openaction", "/aa ", "/launch", "/embeddedfile", "/submitform",
}

var avELFterms = []string{
	"curl ", "wget ", "bash -c", "/dev/tcp/", "ld_preload", "ptrace", "crontab", "xmrig", "monero",
}

var avTextCmdRules = []avCmdRule{
	avCmdRuleOf([]string{"certutil-download"}, []string{"certutil"}, `certutil(?:\.exe)?[^\n]{0,40}-urlcache\b`),
	avCmdRuleOf([]string{"powershell-encoded"}, []string{"powershell", "pwsh"}, `(?:powershell|pwsh)(?:\.exe)?[^\n]{0,80}-(?:enc|ec|encodedcommand)\b`),
	avCmdRuleOf([]string{"shadow-copy-delete"}, []string{"vssadmin", "wmic", "shadowcopy"}, `vssadmin(?:\.exe)?[^\n]{0,40}delete\s+shadows|shadowcopy\s+delete`),
	avCmdRuleOf([]string{"mshta-download"}, []string{"mshta"}, `mshta(?:\.exe)?[^\n]*(?:https?://|javascript:)`),
	avCmdRuleOf([]string{"bitsadmin-download"}, []string{"bitsadmin"}, `bitsadmin(?:\.exe)?[^\n]{0,40}/transfer\b`),
	avCmdRuleOf([]string{"certutil-decode"}, []string{"certutil"}, `certutil(?:\.exe)?[^\n]{0,40}-decode\b`),
	avCmdRuleOf([]string{"reg-add-run"}, []string{"reg add", "reg.exe add"}, `reg(?:\.exe)?\s+add[^\n]*\\currentversion\\run\b`),
	avCmdRuleOf([]string{"office-payload"}, []string{"comobject", "createobject"}, `(?:createobject|comobject)\s*\(\s*["'](?:wscript\.shell|shell\.application|scripting\.filesystemobject|msxml2\.serverxmlhttp)`),
	avCmdRuleOf([]string{"downloadstring"}, []string{"downloadstring", "downloadfile", "downloaddata"}, `\b(?:downloadstring|downloadfile|downloaddata)\b`),
}

var (
	avScriptDownloadRe = regexp.MustCompile(`(\b(curl|wget)(\.exe)?[ \t]+|\b(invoke-webrequest|invoke-restmethod|start-bitstransfer)\b|\biwr[ \t]+|net\.webclient\b|\bbitsadmin(\.exe)?[^\n]{0,24}/transfer\b|\bcertutil(\.exe)?[^\n]{0,40}-urlcache\b)`)
	avURL              = regexp.MustCompile(`(?i)https?://[a-z0-9][a-z0-9.\-]+\.[a-z]{2,}`)
)
