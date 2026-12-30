package main

import (
	"bytes"
	"regexp"
	"strings"
)

// Contextual command analysis (false-positive hardening).
//
// A bare keyword in documentation, a comment, a string literal or a table of
// terms is not malware evidence. Text and script rules therefore require a
// command-shaped combination of indicators on one line, while source-code
// files are masked (comments and literals) before matching. Scripts add a
// download-capability combination (download command plus URL). URLs are
// reported only when the host itself is suspicious (IP literal, onion,
// punycode, well-known shortener), not for ordinary documentation links.

type avCmdRule struct {
	terms []string
	any   []string // cheap lowercase keyword prefilter; at least one must occur
	all   []*regexp.Regexp
}

func avCmdRuleOf(terms, any []string, patterns ...string) avCmdRule {
	r := avCmdRule{terms: terms, any: any}
	for _, p := range patterns {
		r.all = append(r.all, regexp.MustCompile(p))
	}
	return r
}

// match reports whether the rule fires and where its primary (first) pattern
// starts. Secondary patterns only have to occur on the same line.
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
	start := 0
	for i, re := range r.all {
		loc := re.FindIndex(low)
		if loc == nil {
			return 0, false
		}
		if i == 0 {
			start = loc[0]
		}
	}
	return start, true
}

// avCommandPosition reports whether a rule match starts at a command position
// of a plain text/markup line: after optional leading whitespace and shell
// prompt characters, or inside a type-qualified call such as
// [Text.Encoding]::FromBase64String at the start of the line. A match in the
// middle of a prose sentence ("for example powershell -encodedcommand ..." or
// a comma-separated list of indicators) is only a mention. Scripts and
// source-code files are not restricted by this anchor.
func avCommandPosition(low []byte, start int) bool {
	if start <= 0 {
		return true
	}
	prefix := bytes.TrimPrefix(low[:start], []byte{0xef, 0xbb, 0xbf}) // UTF-8 BOM
	prefix = bytes.TrimLeft(prefix, " \t")
	if len(prefix) == 0 {
		return true
	}
	prompt := false
	for _, c := range prefix {
		// Spaces/tabs after a prompt are allowed ("$ cmd", "> cmd"); prose
		// prefixes fail here because they contain letters/punctuation. '#'
		// is deliberately not a prompt: "# command" is a Markdown heading or
		// a comment line and should stay a mention in documentation.
		if c == ' ' || c == '\t' {
			continue
		}
		if c == '$' || c == '>' || c == '%' {
			prompt = true
			continue
		}
		prompt = false
		break
	}
	if prompt {
		return true
	}
	if bytes.ContainsAny(prefix, " \t") {
		return false
	}
	// Type/cast prefix like [convert]:: or [text.encoding]:: (no spaces).
	for _, c := range prefix {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '[' || c == ']' || c == ':') {
			return false
		}
	}
	return true
}

// avTextCmdRules are evaluated on lowercased lines of text files and scripts.
var avTextCmdRules = []avCmdRule{
	// PowerShell encoded command: powershell/pwsh ... -enc / -encodedcommand / -ec / -e.
	avCmdRuleOf([]string{"powershell/pwsh", "encodedcommand"}, []string{"powershell", "pwsh"},
		`\b(powershell|pwsh)(\.exe)?\b[^\n]{0,64}[-/](encodedcommand|enc|ec|e)\b`),
	// PowerShell with a command-line switch combined with download/expression
	// keywords. The switch is required so that prose lists of keywords
	// ("powershell encodedcommand, certutil, ... Invoke-WebRequest ...") do
	// not combine into a fake command.
	avCmdRuleOf([]string{"powershell/pwsh", "download/expression"}, []string{"powershell", "pwsh"},
		`\b(powershell|pwsh)(\.exe)?[ \t]+[-/][^\n]{0,200}(downloadstring|downloadfile|invoke-expression|\biex\b|frombase64string|net\.webclient|invoke-webrequest|\biwr\b|start-bitstransfer|downloadstringasync)`),
	// Hidden PowerShell window plus a command/URL indicator.
	avCmdRuleOf([]string{"powershell/pwsh", "hidden window"}, []string{"powershell", "pwsh"},
		`\b(powershell|pwsh)(\.exe)?\b[^\n]{0,120}[-/](windowstyle|w|win)\s+hidden\b`,
		`(-(c|command|f|file|ep|executionpolicy|nop|noprofile)\b|https?://|\biex\b|invoke-expression|download|frombase64string|\.ps1\b|cmd(\.exe)?\b)`),
	// IEX / Invoke-Expression invoked with an expression, pulling remote or
	// encoded content. Requiring an argument opener keeps prose lists such as
	// "Invoke-Expression, DownloadString" from combining.
	avCmdRuleOf([]string{"invoke-expression", "download/remote"}, []string{"iex", "invoke-expression"},
		`\b(iex|invoke-expression)\b[ \t]*[\($"'][^\n]{0,180}(downloadstring|downloadfile|net\.webclient|invoke-webrequest|start-bitstransfer|frombase64string|https?://)`),
	// frombase64string together with execution or a downloader.
	avCmdRuleOf([]string{"frombase64string", "decode/execute"}, []string{"frombase64string"},
		`frombase64string[^\n]{0,160}\b(iex|invoke-expression|downloadstring|net\.webclient|invoke-webrequest|start-bitstransfer|createinstance|invoke)\b`),
	avCmdRuleOf([]string{"frombase64string", "decode/execute"}, []string{"frombase64string"},
		`\b(iex|invoke-expression)\b[ \t]*[\($"'][^\n]{0,160}frombase64string`),
	// certutil as downloader/decoder.
	avCmdRuleOf([]string{"certutil", "urlcache/decode"}, []string{"certutil"},
		`\bcertutil(\.exe)?\b[^\n]{0,140}(-urlcache|-decode|-decodehex)\b`),
	// bitsadmin transfer.
	avCmdRuleOf([]string{"bitsadmin", "transfer"}, []string{"bitsadmin"},
		`\bbitsadmin(\.exe)?\b[^\n]{0,140}(/transfer|/addfile|/create)\b`),
	// mshta running a remote or inline script.
	avCmdRuleOf([]string{"mshta", "remote/script url"}, []string{"mshta"},
		`\bmshta(\.exe)?\b[^\n]{0,100}(https?://|javascript:|vbscript:|about:)`),
	// Persistence through the Run key combined with a script/download indicator.
	avCmdRuleOf([]string{"reg add Run", "persistence/exec"}, []string{"reg"},
		`\breg(\.exe)?\s+add\b[^\n]{0,200}(\\run\b|\\runonce\b|currentversion\\run)`,
		`(powershell|pwsh|mshta|certutil|bitsadmin|https?://|wscript|cscript|curl|wget|frombase64string|encodedcommand|\biex\b)`),
	// Scheduled task created from a script/download indicator.
	avCmdRuleOf([]string{"schtasks /create", "persistence/exec"}, []string{"schtasks"},
		`\bschtasks(\.exe)?\b[^\n]{0,160}/create\b`,
		`(powershell|pwsh|mshta|certutil|bitsadmin|https?://|wscript|cscript|curl|wget|frombase64string|encodedcommand|\biex\b)`),
	// Download piped straight into an interpreter.
	avCmdRuleOf([]string{"curl/wget", "pipe to shell"}, []string{"curl", "wget", "fetch"},
		`\b(curl|wget|fetch)\b[^\n]{0,260}\|[ \t]*(sudo[ \t]+)?(env[ \t]+)?(sh|bash|zsh|dash|ksh|pwsh|powershell|cmd(\.exe)?|iex|invoke-expression|python[0-9.]*|perl|ruby|node)\b`),
	// Download followed by execution in one command chain.
	avCmdRuleOf([]string{"download", "execute chain"}, []string{"curl", "wget", "invoke-webrequest", "iwr", "invoke-restmethod", "start-bitstransfer", "downloadstring", "downloadfile"},
		`\b(curl|wget|invoke-webrequest|\biwr\b|invoke-restmethod|start-bitstransfer|downloadstring|downloadfile)\b[^\n]{0,260}https?://[^\n]{0,220}(&&|;|\|)[ \t]*(sh|bash|zsh|pwsh|powershell|cmd(\.exe)?|wscript|cscript|mshta|iex|invoke-expression|start-process|chmod|python[0-9.]*|perl)\b`),
	// PowerShell/web downloader writing a file or starting a process.
	avCmdRuleOf([]string{"download", "outfile/execute"}, []string{"invoke-webrequest", "iwr", "invoke-restmethod", "start-bitstransfer", "downloadstring", "downloadfile"},
		`\b(invoke-webrequest|\biwr\b|invoke-restmethod|start-bitstransfer|downloadstring|downloadfile)\b[^\n]{0,260}https?://[^\n]{0,220}(-outfile|start-process|\biex\b|invoke-expression)`),
	// Downloader output piped into Invoke-Expression.
	avCmdRuleOf([]string{"download", "invoke-expression"}, []string{"downloadstring", "downloadfile", "invoke-webrequest", "start-bitstransfer"},
		`\b(downloadstring|downloadfile|invoke-webrequest|start-bitstransfer)\b[^\n]{0,200}\|[ \t]*(iex|invoke-expression)\b`),
	// cmd.exe /c or /k wrapping a script interpreter or downloader.
	avCmdRuleOf([]string{"cmd.exe", "nested command"}, []string{"cmd"},
		`\bcmd(\.exe)?\b[^\n]{0,12}/(c|k)\b[^\n]{0,140}(powershell|pwsh|certutil|bitsadmin|mshta|curl|wget|reg\s+add|schtasks|wmic|wscript|cscript)\b`),
	// regsvr32 scriptlet (Squiblydoo).
	avCmdRuleOf([]string{"regsvr32", "remote scriptlet"}, []string{"regsvr32"},
		`\bregsvr32(\.exe)?\b[^\n]{0,180}/i:https?://`),
	// Windows Script Host fetching a remote script.
	avCmdRuleOf([]string{"wscript/cscript", "remote url"}, []string{"wscript", "cscript"},
		`\b(wscript|cscript)(\.exe)?\b[^\n]{0,100}https?://`),
	// WMI process creation with a script/download indicator.
	avCmdRuleOf([]string{"wmic", "process create"}, []string{"wmic"},
		`\bwmic(\.exe)?\b[^\n]{0,80}process\s+call\s+create\b[^\n]{0,160}(powershell|pwsh|cmd|certutil|bitsadmin|mshta|https?://)`),
	// Mining pool URL or xmrig with pool/wallet options.
	avCmdRuleOf([]string{"stratum", "mining pool"}, []string{"stratum+"},
		`\bstratum\+(tcp|ssl)://`),
	avCmdRuleOf([]string{"xmrig", "mining pool"}, []string{"xmrig"},
		`\bxmrig(\.exe)?\b[^\n]{0,200}(--url|-o[ \t]+|--donate-level)`),
}

// avScriptDownloadRe is the download-command half of the script capability
// combination. Together with any URL on a non-comment line it marks a script
// as a remote downloader. Commands require command-shaped spelling (curl/wget
// followed by an argument, cmdlets, .NET WebClient, bitsadmin/certutil
// switches), so ordinary identifiers such as a JS function named
// downloadFile(url) are not mistaken for a downloader.
var avScriptDownloadRe = regexp.MustCompile(`(\b(curl|wget)(\.exe)?[ \t]+|\b(invoke-webrequest|invoke-restmethod|start-bitstransfer)\b|\biwr[ \t]+|net\.webclient\b|\bbitsadmin(\.exe)?[^\n]{0,24}/transfer\b|\bcertutil(\.exe)?[^\n]{0,40}-urlcache\b)`)

// avCodeExts lists source-code extensions whose comments and string literals
// are data/tables, not commands. The files are still scanned (signatures, URLs
// outside literals, non-literal tokens); only quoted text and comments are
// masked for contextual command rules.
var avCodeExts = map[string]bool{
	".go": true, ".c": true, ".h": true, ".cc": true, ".cpp": true, ".cxx": true, ".hpp": true, ".hh": true,
	".m": true, ".mm": true, ".java": true, ".kt": true, ".kts": true, ".scala": true, ".groovy": true,
	".gradle": true, ".cs": true, ".rs": true, ".swift": true, ".dart": true, ".js": true, ".jsx": true,
	".mjs": true, ".cjs": true, ".ts": true, ".tsx": true, ".vue": true, ".svelte": true, ".php": true,
	".rb": true, ".pl": true, ".pm": true, ".py": true, ".pyw": true, ".r": true, ".jl": true, ".nim": true,
	".ex": true, ".exs": true, ".cr": true,
}

// avHashCodeExts use '#' line comments; the others use '//' and inline /* */.
var avHashCodeExts = map[string]bool{
	".py": true, ".pyw": true, ".rb": true, ".pl": true, ".pm": true, ".r": true, ".jl": true, ".nim": true, ".ex": true, ".exs": true, ".cr": true,
}

// avConfigExts are declarative configuration/manifest files (CI workflows,
// JSON schemas, project/build settings). They are still fully byte-scanned
// for signatures, hashes, coverage and URL host classification, but embedded
// commands in values or multiline blocks are configuration data, not a
// payload executed by opening an archive. This avoids blocking ordinary
// repositories whose CI workflow downloads a build tool with iwr/curl.
var avConfigExts = map[string]bool{
	".yml": true, ".yaml": true, ".json": true, ".toml": true, ".ini": true, ".cfg": true, ".conf": true,
	".xml": true, ".csproj": true, ".props": true, ".targets": true, ".plist": true,
}

// avCodeState carries multi-line comment/raw-string state between complete
// lines of one source-code file.
type avCodeState struct {
	blockComment bool
	tripleQuote  byte
	rawTick      bool
}

func avScriptBlockMarkers(ext string) (open, close []byte) {
	switch ext {
	case ".ps1":
		return []byte("<#"), []byte("#>")
	case ".js", ".jse", ".wsf", ".hta":
		return []byte("/*"), []byte("*/")
	}
	return nil, nil
}

func avScriptCommentLine(ext string, low []byte) bool {
	t := bytes.TrimLeft(low, " \t\r")
	if len(t) == 0 {
		return true
	}
	switch ext {
	case ".sh":
		return t[0] == '#'
	case ".ps1":
		return t[0] == '#' || bytes.HasPrefix(t, []byte("<#"))
	case ".bat", ".cmd":
		if bytes.HasPrefix(t, []byte("::")) {
			return true
		}
		t = bytes.TrimPrefix(t, []byte("@"))
		return bytes.HasPrefix(t, []byte("rem ")) || bytes.HasPrefix(t, []byte("rem\t")) || bytes.Equal(t, []byte("rem"))
	case ".js", ".jse", ".wsf", ".hta":
		return bytes.HasPrefix(t, []byte("//")) || bytes.HasPrefix(t, []byte("/*")) || t[0] == '*'
	case ".vbs", ".vbe":
		return t[0] == '\'' || bytes.HasPrefix(t, []byte("rem ")) || bytes.HasPrefix(t, []byte("rem\t"))
	}
	return false
}

func avAllSpace(b []byte) bool {
	for _, c := range b {
		if c != ' ' && c != '\t' && c != '\r' {
			return false
		}
	}
	return true
}

// maskCodeLine returns a same-length lowercased copy of lowLine with comments
// and string/rune literals replaced by spaces, and the updated cross-line
// comment/raw-string state. It is used only for source-code extensions so
// that definition tables, comments and embedded test fixtures are data for
// the contextual command rules.
func (s *avStream) maskCodeLine(lowLine []byte, lineStart bool, st avCodeState) ([]byte, avCodeState) {
	if cap(s.mask) < len(lowLine) {
		s.mask = make([]byte, len(lowLine))
	} else {
		s.mask = s.mask[:len(lowLine)]
	}
	out := s.mask
	for i := range out {
		out[i] = ' '
	}
	n := len(lowLine)
	// Continue multi-line block comment / triple-quoted string / raw string.
	if !s.srcHash && st.blockComment {
		j := bytes.Index(lowLine, []byte("*/"))
		if j >= 0 {
			st.blockComment = false
		}
		return out, st
	}
	if s.srcHash && st.tripleQuote != 0 {
		mark := []byte{st.tripleQuote, st.tripleQuote, st.tripleQuote}
		if bytes.Index(lowLine, mark) >= 0 {
			st.tripleQuote = 0
		}
		return out, st
	}
	if !s.srcHash && st.rawTick {
		if bytes.IndexByte(lowLine, '`') >= 0 {
			st.rawTick = false
		}
		return out, st
	}
	for i := 0; i < n; i++ {
		c := lowLine[i]
		if !s.srcHash && c == '/' && i+1 < n {
			if lowLine[i+1] == '/' {
				break
			}
			if lowLine[i+1] == '*' {
				j := bytes.Index(lowLine[i+2:], []byte("*/"))
				if j < 0 {
					if lineStart {
						st.blockComment = true
					}
					break
				}
				i = i + 2 + j + 1
				continue
			}
		}
		if s.srcHash && c == '#' {
			break
		}
		if s.srcHash && (c == '"' || c == '\'') && i+2 < n && lowLine[i+1] == c && lowLine[i+2] == c {
			j := bytes.Index(lowLine[i+3:], []byte{c, c, c})
			if j < 0 {
				if lineStart {
					st.tripleQuote = c
				}
				break
			}
			i = i + 3 + j + 2
			continue
		}
		if c == '"' || c == '\'' {
			i++
			for i < n {
				if lowLine[i] == '\\' {
					i += 2
					continue
				}
				if lowLine[i] == c {
					break
				}
				i++
			}
			continue
		}
		if c == '`' && !s.srcHash {
			j := bytes.IndexByte(lowLine[i+1:], '`')
			if j < 0 {
				if lineStart {
					st.rawTick = true
				}
				break
			}
			i = i + 1 + j
			continue
		}
		out[i] = c
	}
	return out, st
}

func (s *avStream) addEvidence(terms ...string) {
	for _, t := range terms {
		if t == "" {
			continue
		}
		if s.evSeen == nil {
			s.evSeen = map[string]bool{}
		}
		if s.evSeen[t] {
			continue
		}
		if len(s.evHits) >= 32 {
			continue
		}
		s.evSeen[t] = true
		s.evHits = append(s.evHits, t)
	}
}

// collectURLs records unique structurally suspicious URL hosts from a
// non-comment text/script line chunk or a PDF window chunk. The 64-finding
// cap applies to suspicious hosts only: ordinary documentation URLs are not
// counted, so 64+ links to example.org/github.com can no longer hide a later
// malicious IP-literal URL. Matches are scanned in batches because a single
// FindAllSubmatchIndex(text, 64) call would never see match #65 on one line.
// On a non-final chunk a match touching the chunk end is deferred: the next
// window (with overlap) or EOF will see the whole host.
func (s *avStream) collectURLs(text []byte, _ uint64, complete bool) {
	if len(s.urlHosts) >= avURLFindingLimit || !avContainsHTTP(text) {
		return
	}
	off := 0
	for off < len(text) && len(s.urlHosts) < avURLFindingLimit {
		matches := avURL.FindAllSubmatchIndex(text[off:], 64)
		if len(matches) == 0 {
			break
		}
		advance := 0
		for _, m := range matches {
			advance = m[1]
			if !complete && off+m[1] == len(text) {
				continue
			}
			host := strings.ToLower(string(text[off+m[2] : off+m[3]]))
			if !avURLSuspicious(host) {
				continue
			}
			if s.urlHostSeen == nil {
				s.urlHostSeen = map[string]bool{}
			}
			if s.urlHostSeen[host] {
				continue
			}
			s.urlHostSeen[host] = true
			s.urlHosts = append(s.urlHosts, host)
			if len(s.urlHosts) >= avURLFindingLimit {
				break
			}
		}
		if advance == 0 {
			break
		}
		off += advance
	}
}

// collectURLsDoc ignores URLs inside `inline code` spans of documentation and
// plain text: a quoted example such as `http://example.com@203.0.113.9/x` in a
// journal or README is a mention, not a live link. URLs outside backticks
// still go through collectURLs (which applies the suspicious-host cap).
func (s *avStream) collectURLsDoc(text []byte, complete bool) {
	if !avContainsHTTP(text) {
		return
	}
	start := 0
	inCode := false
	for i := 0; i < len(text); i++ {
		if text[i] != '`' {
			continue
		}
		if !inCode && i > start {
			// The segment ends at a backtick, so a URL in it is complete.
			s.collectURLs(text[start:i], 0, true)
		}
		inCode = !inCode
		start = i + 1
	}
	if !inCode && start < len(text) {
		s.collectURLs(text[start:], 0, complete)
	}
}

// analyzeContextLine applies contextual command rules, script download
// capability tracking and URL collection to one lowercased line segment.
func (s *avStream) analyzeContextLine(lowLine []byte, absStart uint64, lineStart, complete, persist bool) {
	if len(lowLine) == 0 {
		return
	}
	text := lowLine
	if s.isScript {
		if lineStart {
			// PowerShell <# ... #> and JS-style /* ... */ block comments.
			if open, close := avScriptBlockMarkers(s.ext); open != nil {
				if s.codeState.blockComment {
					if persist && bytes.Contains(lowLine, close) {
						s.codeState.blockComment = false
					}
					return
				}
				if idx := bytes.Index(lowLine, open); idx >= 0 {
					rest := lowLine[idx+len(open):]
					if bytes.Contains(rest, close) {
						cidx := idx + len(open) + bytes.Index(rest, close) + len(close)
						lowLine = append(lowLine[:idx:idx], lowLine[cidx:]...)
					} else {
						if persist {
							s.codeState.blockComment = true
						}
						lowLine = lowLine[:idx]
					}
					if avAllSpace(lowLine) {
						return
					}
				}
			}
			if avScriptCommentLine(s.ext, lowLine) {
				return
			}
		}
		// The block-comment branch above may have shortened the line.
		text = lowLine
	} else if s.srcCode {
		// Continuation chunks of an extremely long source line are not
		// analysed: the prefix chunk already saw the opening quote/comment
		// marker (or the line is generated data), and re-analysing a suffix
		// without its lexical context would turn a multi-megabyte string
		// literal into apparent commands.
		if !lineStart {
			return
		}
		masked, st := s.maskCodeLine(lowLine, lineStart, s.codeState)
		if persist && lineStart {
			s.codeState = st
		}
		text = masked
		if avAllSpace(text) {
			return
		}
	}
	// In plain documentation/markup, a command-shaped combination only counts
	// at a command position (start of line/prompt). A match in the middle of a
	// prose sentence or a list of terms/indicators is a mention, not a payload.
	// Scripts use the same patterns unanchored; source files were masked above.
	docText := !s.isScript && !s.srcCode
	configData := docText && avConfigExts[s.ext]
	var prefilterMask uint64
	prefilterReady := false
	if !configData || s.isScript {
		if avRulePrefilterAC != nil {
			prefilterMask = avRulePrefilterAC.scanLineMask(text, false)
			prefilterReady = true
		}
	}
	if !configData {
		for i := range avTextCmdRules {
			if prefilterReady && len(avTextCmdRules[i].any) > 0 && prefilterMask&(uint64(1)<<uint(i)) == 0 {
				continue
			}
			if pos, ok := avTextCmdRules[i].match(text); ok {
				if docText && !avCommandPosition(text, pos) {
					continue
				}
				s.evStrong = true
				s.addEvidence(avTextCmdRules[i].terms...)
			}
		}
	}
	if s.isScript {
		if (!prefilterReady || prefilterMask&(uint64(1)<<avPrefilterBitDownload) != 0) && avScriptDownloadRe.Match(text) {
			s.scrDownload = true
		}
		if (!prefilterReady || prefilterMask&(uint64(1)<<avPrefilterBitHTTP) != 0) && avURL.Match(text) {
			s.scrURL = true
		}
		if s.scrDownload && s.scrURL {
			s.evStrong = true
			s.addEvidence("remote download", "url")
		}
	}
	if docText {
		s.collectURLsDoc(text, complete)
	} else {
		s.collectURLs(text, absStart, complete)
	}
}

// scanContext walks complete lines of a window. A line is assigned to the
// window whose new bytes contain its terminating newline, so every line is
// processed exactly once even though windows overlap. Short trailing lines
// without a newline are deferred to the next window/EOF; very long lines are
// analysed in bounded chunks as they stream.
func (s *avStream) scanContext(window, low []byte, windowStart, newStart, windowEnd uint64, final bool) {
	n := len(window)
	if n == 0 {
		return
	}
	newOff := 0
	if newStart > windowStart {
		d := newStart - windowStart
		if d > uint64(n) {
			d = uint64(n)
		}
		newOff = int(d)
	}
	segStart := 0
	if newOff > 0 {
		if j := bytes.LastIndexByte(window[:newOff], '\n'); j >= 0 {
			segStart = j + 1
		}
	}
	lineStart := windowStart == 0 || segStart > 0
	search := newOff
	if search < segStart {
		search = segStart
	}
	for search < n {
		rel := bytes.IndexByte(window[search:], '\n')
		if rel < 0 {
			break
		}
		i := search + rel
		if i > segStart {
			s.analyzeContextLine(low[segStart:i], windowStart+uint64(segStart), lineStart, true, true)
		}
		segStart = i + 1
		lineStart = true
		search = i + 1
	}
	segLen := n - segStart
	if segLen <= 0 {
		return
	}
	if final {
		s.analyzeContextLine(low[segStart:n], windowStart+uint64(segStart), lineStart, true, true)
	} else if segLen >= avLongLineChunk {
		s.analyzeContextLine(low[segStart:n], windowStart+uint64(segStart), lineStart, false, false)
	}
}

// finishTailContext handles an EOF-terminated final line retained in the
// overlap tail after the last full chunk was processed as non-final.
func (s *avStream) finishTailContext() {
	n := s.tailLen
	if n <= 0 || len(s.buf) < n {
		return
	}
	tail := s.buf[:n]
	low := s.fillLow(tail)
	segStart := 0
	lineStart := false
	if idx := bytes.LastIndexByte(tail, '\n'); idx >= 0 {
		segStart = idx + 1
		lineStart = true
	}
	if segStart >= n {
		return
	}
	s.analyzeContextLine(low[segStart:], s.pos-uint64(n)+uint64(segStart), lineStart, true, true)
}

// avURLShorteners are well-known generic redirect/shortener services. A URL
// on such a host is reported for review; ordinary hosts are not.
var avURLShorteners = map[string]bool{
	"bit.ly": true, "tinyurl.com": true, "t.co": true, "goo.gl": true, "is.gd": true, "ow.ly": true,
	"buff.ly": true, "cutt.ly": true, "rebrand.ly": true, "rb.gy": true, "shorturl.at": true, "tiny.cc": true,
	"adf.ly": true, "s.id": true, "lnkd.in": true, "bit.do": true, "soo.gd": true, "clck.ru": true, "v.gd": true,
}

// avURLSuspicious reports hosts that are suspicious by structure or generic
// reputation (IP literal, numeric host, punycode, .onion/.i2p, shortener).
// Documentation/infrastructure domains (github.com, example.org, apache.org,
// json-schema.org, ...) are ordinary and do not produce URL findings by
// themselves; URL evidence still strengthens command combinations.
func avURLSuspicious(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if h == "" {
		return false
	}
	if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		return true // IPv6 literal
	}
	if strings.Contains(h, "xn--") {
		return true
	}
	for _, tld := range []string{".onion", ".i2p", ".bit"} {
		if strings.HasSuffix(h, tld) {
			return true
		}
	}
	parts := strings.Split(h, ".")
	if len(parts) == 4 {
		ip := true
		for _, p := range parts {
			if p == "" {
				ip = false
				break
			}
			for i := 0; i < len(p); i++ {
				if p[i] < '0' || p[i] > '9' {
					ip = false
					break
				}
			}
			if !ip {
				break
			}
		}
		if ip {
			return true
		}
	}
	if len(parts) == 1 {
		numeric := true
		for i := 0; i < len(h); i++ {
			if h[i] < '0' || h[i] > '9' {
				numeric = false
				break
			}
		}
		if numeric {
			return true
		}
	}
	if avURLShorteners[h] {
		return true
	}
	if len(parts) >= 2 && avURLShorteners[strings.Join(parts[len(parts)-2:], ".")] {
		return true
	}
	return false
}
