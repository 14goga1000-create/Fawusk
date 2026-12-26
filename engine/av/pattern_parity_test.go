package av

import (
	"bytes"
	"math/rand"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

var oldCmdPatterns = []*regexp.Regexp{
	regexp.MustCompile(`certutil(?:\.exe)?[^\n]{0,40}-urlcache\b`),
	regexp.MustCompile(`(?:powershell|pwsh)(?:\.exe)?[^\n]{0,80}-(?:enc|ec|encodedcommand)\b`),
	regexp.MustCompile(`vssadmin(?:\.exe)?[^\n]{0,40}delete\s+shadows|shadowcopy\s+delete`),
	regexp.MustCompile(`mshta(?:\.exe)?[^\n]*(?:https?://|javascript:)`),
	regexp.MustCompile(`bitsadmin(?:\.exe)?[^\n]{0,40}/transfer\b`),
	regexp.MustCompile(`certutil(?:\.exe)?[^\n]{0,40}-decode\b`),
	regexp.MustCompile(`reg(?:\.exe)?\s+add[^\n]*\\currentversion\\run\b`),
	regexp.MustCompile(`(?:createobject|comobject)\s*\(\s*["'](?:wscript\.shell|shell\.application|scripting\.filesystemobject|msxml2\.serverxmlhttp)`),
	regexp.MustCompile(`\b(?:downloadstring|downloadfile|downloaddata)\b`),
}

var (
	oldDownloadRe = regexp.MustCompile(`(\b(curl|wget)(\.exe)?[ \t]+|\b(invoke-webrequest|invoke-restmethod|start-bitstransfer)\b|\biwr[ \t]+|net\.webclient\b|\bbitsadmin(\.exe)?[^\n]{0,24}/transfer\b|\bcertutil(\.exe)?[^\n]{0,40}-urlcache\b)`)
	oldURLRe      = regexp.MustCompile(`(?i)https?://[a-z0-9][a-z0-9.\-]+\.[a-z]{2,}`)
	oldPDFObjRe   = regexp.MustCompile(`(?m)\b\d+\s+\d+\s+obj\b`)
	oldPSEncRe    = regexp.MustCompile(`(?i)(?:-encodedcommand|-enc|-ec|-e)\s+["']?([A-Za-z0-9+/]{12,}={0,2})`)
	oldFromB64Re  = regexp.MustCompile(`(?i)frombase64string\s*\(\s*['"]([A-Za-z0-9+/]{12,}={0,2})['"]`)
	oldB64BlobRe  = regexp.MustCompile(`[A-Za-z0-9+/]{32,}={0,2}`)
	oldFromCharRe = regexp.MustCompile(`(?i)fromcharcode\s*\(([0-9,\s]{10,})\)`)
	oldHexEscRe   = regexp.MustCompile(`(?:\\x[0-9a-fA-F]{2}){8,}`)
	oldPctEscRe   = regexp.MustCompile(`(?:%u[0-9a-fA-F]{4}){4,}|(?:%[0-9a-fA-F]{2}){8,}`)
	oldChrSeqRe   = regexp.MustCompile(`(?i)chr\s*\(\s*(?:&?h[0-9a-f]+|\d+)\s*\)(?:\s*[&+]\s*chr\s*\(\s*(?:&?h[0-9a-f]+|\d+)\s*\)){3,}`)
	oldStrRevRe   = regexp.MustCompile(`(?i)strreverse\s*\(\s*["']([^"']{4,512})["']\s*\)`)
)

func TestPatternBuiltinsParity(t *testing.T) {
	seeds := []string{
		"certutil.exe -urlcache -split -f http://x", "certutil -urlcachex", "CERTUTIL.EXE  -URLCACHE",
		"powershell.exe -enc AAAA", "pwsh -encodedcommand x", "powershell -encx", "pwsh.e -ec x",
		"vssadmin.exe delete shadows /all", "vssadmin delete  shadows", "vssadmin deletex shadows", "shadowcopy delete", "shadowcopy  delete",
		"mshta http://a.b/x", "mshta.exe javascript:alert(1)", "mshta https://q", "mshta.exe x",
		"bitsadmin /transfer j", "bitsadmin.exe /transferx", "certutil -decode a", "certutil.exe -decodex",
		`reg add hkcu\software\microsoft\windows\currentversion\run /v x`, `reg.exe add \\currentversion\runx`, "reg  add x \\currentversion\\run",
		`CreateObject("WScript.Shell")`, `comobject ( 'shell.application' )`, `createobject("msxml2.serverxmlhttp.6.0")`, `createobject("other")`,
		"downloadstring", "xdownloadstringy", "downloadfile(", "downloaddata",
		"curl http://a.b", "curl.exe x", "curl\tx", "curlx http", "wget  x", "invoke-webrequest x", "invoke-webrequestx",
		"iwr x", "iwr\tx", "iwrx ", "net.webclient", "net.webclientx", "bitsadmin /transfer", "certutil -urlcache",
		"http://a.bc", "http://ab.cd", "https://ab.cd", "ftp://ab.cd", "http://ab.c", "http://a-b.cd", "http://a..cd", "HTTP://AB.CD", "http://ab.cd.e",
		"1 0 obj", "x 12 34 obj y", "12 34 objx", "123 4 obj", "9 123 4 obj", "a1 2 obj", "1  2\n obj",
	}
	// random lowercase lines from a small alphabet containing rule tokens
	tokens := []string{"certutil", ".exe", " ", "-urlcache", "-decode", "powershell", "pwsh", "-enc", "-enc", "-encodedcommand", "vssadmin", "delete", "shadows", "shadowcopy", "mshta", "http", "https://", "javascript:", "bitsadmin", "/transfer", "reg", "add", "\\currentversion\\run", "createobject", "comobject", "wscript.shell", "\"", "'", "(", ")", "downloadstring", "downloadfile", "downloaddata", "curl", "wget", "invoke-webrequest", "invoke-restmethod", "start-bitstransfer", "iwr", "net.webclient", "\t", "\n", "x", "1", "2", "obj", "abc", "-", "/", ":"}
	rng := rand.New(rand.NewSource(4242))
	var corpus [][]byte
	for _, s := range seeds {
		corpus = append(corpus, []byte(s))
	}
	for i := 0; i < 4000; i++ {
		var b bytes.Buffer
		n := 1 + rng.Intn(10)
		for k := 0; k < n; k++ {
			b.WriteString(tokens[rng.Intn(len(tokens))])
		}
		corpus = append(corpus, b.Bytes())
	}
	for _, raw := range corpus {
		low := bytes.ToLower(raw)
		for ri := range avTextCmdRules {
			_, got := avTextCmdRules[ri].match(low)
			anyOK := len(avTextCmdRules[ri].any) == 0
			for _, kw := range avTextCmdRules[ri].any {
				if bytes.Contains(low, []byte(kw)) {
					anyOK = true
					break
				}
			}
			want := anyOK && oldCmdPatterns[ri].FindIndex(low) != nil
			if got != want {
				t.Fatalf("cmd rule %d mismatch on %q: got %v want %v", ri, low, got, want)
			}
		}
		if got, want := avScriptDownloadMatch(low), oldDownloadRe.Match(low); got != want {
			t.Fatalf("download mismatch on %q: got %v want %v", low, got, want)
		}
		if got, want := avURLMatch(raw), oldURLRe.Match(raw); got != want {
			t.Fatalf("url mismatch on %q: got %v want %v", raw, got, want)
		}
		if got, want := avV2CountPDFObjects(raw, 2048), len(oldPDFObjRe.FindAllIndex(raw, 2048)); got != want {
			t.Fatalf("pdf obj count mismatch on %q: got %d want %d", raw, got, want)
		}
	}
}

func TestPatternExtractParity(t *testing.T) {
	seeds := []string{
		"-enc QUJDREVGR0hJSktMTU5P", "-ENC 'QUJDREVGR0hJSktMTU5P'", "-encodedcommand QUJDREVGR0hJSktMTU5P==",
		"-e QUJDREVGR0hJSk", "x -enc QUJDREVGR0hJSktMTU5P -enc QUJDREVGR0hJSktMTU5P",
		"FromBase64String('QUJDREVGR0hJSktMTU5P')", "frombase64string ( \"QUJDREVGR0hJSktMTU5P\" )",
		"QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo0NTY3ODkw", "QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo0NTY3ODkw==",
		"QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo0NTY3ODkw===", "QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo0NTY3",
		"fromCharCode(65,66,67,68,69)", "fromCharCode ( 65, 66 ,67,68,69)", "fromCharCode(65,66,67,68,6)",
		`\x41\x42\x43\x44\x45\x46\x47\x48`, `\X41\x42\x43\x44\x45\x46\x47\x48`, `\x41\x42\x43\x44\x45\x46\x47`,
		"%u0041%u0042%u0043%u0044", "%u0041%u0042%u0043", "%41%42%43%44%45%46%47%48", "%41%42%43%44%45%46%47",
		"%U0041%U0042%U0043%U0044", "%u0041%u0042%u0043%u0044%41%42%43%44%45%46%47%48",
		`Chr(65)&Chr(66)&Chr(67)&Chr(68)`, `chr( &h41 ) + chr( h42 ) & chr(67) + chr(68)`,
		`chr(65)&chr(66)&chr(67)`, `chr(65)&chr(66)&chr(67)&chr(68)&chr(69)`,
		`StrReverse("abcde")`, `strreverse ( 'abcd' )`, `STRREVERSE("abc")`, `strreverse("abcde" x)`,
	}
	alphabet := []byte("abcABC012=/+'\"() -_enc%u%U\\xXhH&,;:.frombas64stringchrcode")
	rng := rand.New(rand.NewSource(777))
	var corpus [][]byte
	for _, s := range seeds {
		corpus = append(corpus, []byte(s))
	}
	for i := 0; i < 6000; i++ {
		n := rng.Intn(60)
		b := make([]byte, n)
		for k := range b {
			b[k] = alphabet[rng.Intn(len(alphabet))]
		}
		corpus = append(corpus, b)
	}
	// splice seeds with noise
	for _, s := range seeds {
		for i := 0; i < 80; i++ {
			b := []byte(s)
			if len(b) > 2 {
				off := rng.Intn(len(b))
				b[off] = alphabet[rng.Intn(len(alphabet))]
			}
			corpus = append(corpus, b)
		}
	}
	cmpBytes := func(name string, in []byte, got, want [][]byte) {
		if len(got) != len(want) {
			t.Fatalf("%s len mismatch on %q: got %q want %q", name, in, got, want)
		}
		for i := range got {
			if !bytes.Equal(got[i], want[i]) {
				t.Fatalf("%s[%d] mismatch on %q: got %q want %q", name, i, in, got[i], want[i])
			}
		}
	}
	cmpIdx := func(name string, in []byte, got, want [][2]int) {
		if len(got) != len(want) {
			t.Fatalf("%s len mismatch on %q: got %v want %v", name, in, got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("%s[%d] mismatch on %q: got %v want %v", name, i, in, got[i], want[i])
			}
		}
	}
	toIdx := func(ms [][]int) [][2]int {
		out := make([][2]int, len(ms))
		for i, m := range ms {
			out[i] = [2]int{m[0], m[1]}
		}
		return out
	}
	for _, data := range corpus {
		cmpBytes("psenc", data, avV2FindPSEnc(data, 8), firstGroups(oldPSEncRe.FindAllSubmatch(data, 8)))
		cmpBytes("fromb64", data, avV2FindFromB64(data, 8), firstGroups(oldFromB64Re.FindAllSubmatch(data, 8)))
		cmpIdx("b64blob", data, avV2FindB64Blobs(data, avV2MaxBlobs), toIdx(oldB64BlobRe.FindAllIndex(data, avV2MaxBlobs)))
		cmpBytes("fromchar", data, avV2FindFromChar(data, 8), firstGroups(oldFromCharRe.FindAllSubmatch(data, 8)))
		cmpIdx("hexesc", data, avV2FindHexEsc(data, 8), toIdx(oldHexEscRe.FindAllIndex(data, 8)))
		cmpIdx("pctesc", data, avV2FindPctEsc(data, 8), toIdx(oldPctEscRe.FindAllIndex(data, 8)))
		cmpIdx("chrseq", data, avV2FindChrSeq(data, 8), toIdx(oldChrSeqRe.FindAllIndex(data, 8)))
		cmpBytes("strrev", data, avV2FindStrRev(data, 8), firstGroups(oldStrRevRe.FindAllSubmatch(data, 8)))
		// decoded chr parity
		if bytes.Contains(bytes.ToLower(data), []byte("chr")) {
			if got, want := avV2DecodeChr(data), oldDecodeChr(data); !bytes.Equal(got, want) {
				t.Fatalf("decode chr mismatch on %q: got %q want %q", data, got, want)
			}
		}
	}
}

func firstGroups(ms [][][]byte) [][]byte {
	out := make([][]byte, len(ms))
	for i, m := range ms {
		out[i] = m[1]
	}
	return out
}

func oldDecodeChr(seq []byte) []byte {
	if len(seq) > 65536 {
		seq = seq[:65536]
	}
	re := regexp.MustCompile(`(?i)chr\s*\(\s*(&?h[0-9a-f]+|\d+)\s*\)`)
	out := make([]byte, 0, 64)
	for _, m := range re.FindAllSubmatch(seq, 256) {
		tok := strings.ToLower(string(m[1]))
		var v int64
		var err error
		if strings.HasPrefix(tok, "&h") {
			v, err = strconv.ParseInt(tok[2:], 16, 32)
		} else if strings.HasPrefix(tok, "h") {
			v, err = strconv.ParseInt(tok[1:], 16, 32)
		} else {
			v, err = strconv.ParseInt(tok, 10, 32)
		}
		if err != nil || v < 0 || v > 0x10ffff {
			continue
		}
		if v <= 255 {
			out = append(out, byte(v))
		} else {
			out = utf8.AppendRune(out, rune(v))
		}
	}
	return out
}
