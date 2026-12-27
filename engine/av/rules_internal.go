package av

import "engine/v2/internal/bytex"

type avCmdRule struct {
	terms []string
	any   []string
	fn    func(low []byte) (int, bool)
}

func avCmdRuleOf(terms, any []string, fn func(low []byte) (int, bool)) avCmdRule {
	return avCmdRule{terms: terms, any: any, fn: fn}
}

func (r *avCmdRule) match(low []byte) (int, bool) {
	if r.fn == nil {
		return 0, false
	}
	if len(r.any) > 0 {
		found := false
		for _, kw := range r.any {
			if bytex.Contains(low, []byte(kw)) {
				found = true
				break
			}
		}
		if !found {
			return 0, false
		}
	}
	return r.fn(low)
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
	avCmdRuleOf([]string{"certutil-download"}, []string{"certutil"},
		avRuleWindowMatch([]string{"certutil"}, true, 40, []string{"-urlcache"}, true)),
	avCmdRuleOf([]string{"powershell-encoded"}, []string{"powershell", "pwsh"},
		avRuleWindowMatch([]string{"powershell", "pwsh"}, true, 80, []string{"-encodedcommand", "-enc", "-ec"}, true)),
	avCmdRuleOf([]string{"shadow-copy-delete"}, []string{"vssadmin", "wmic", "shadowcopy"},
		avMatchShadowCopyDelete),
	avCmdRuleOf([]string{"mshta-download"}, []string{"mshta"},
		avRuleWindowMatch([]string{"mshta"}, true, -1, []string{"http://", "https://", "javascript:"}, false)),
	avCmdRuleOf([]string{"bitsadmin-download"}, []string{"bitsadmin"},
		avRuleWindowMatch([]string{"bitsadmin"}, true, 40, []string{"/transfer"}, true)),
	avCmdRuleOf([]string{"certutil-decode"}, []string{"certutil"},
		avRuleWindowMatch([]string{"certutil"}, true, 40, []string{"-decode"}, true)),
	avCmdRuleOf([]string{"reg-add-run"}, []string{"reg add", "reg.exe add"},
		avMatchRegAddRun),
	avCmdRuleOf([]string{"office-payload"}, []string{"comobject", "createobject"},
		avMatchOfficePayload),
	avCmdRuleOf([]string{"downloadstring"}, []string{"downloadstring", "downloadfile", "downloaddata"},
		avMatchWordList([]string{"downloadstring", "downloadfile", "downloaddata"})),
}
