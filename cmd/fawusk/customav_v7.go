package main

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

const (
	avV7MaxEvidence   = 8
	avV7MaxEvidenceLn = 160
	avV7MaxSnippetLen = 140
)

func avV7Sanitize(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == utf8.RuneError || r < 0x20 || r == 0x7f {
			if !space {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		if r == ' ' {
			if space {
				continue
			}
			space = true
		} else {
			space = false
		}
		if b.Len()+utf8.RuneLen(r) > maxBytes {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func avV7Evidence(rule, detail string, extra []string) []string {
	out := make([]string, 0, avV7MaxEvidence)
	add := func(s string) {
		s = avV7Sanitize(s, avV7MaxEvidenceLn)
		if s == "" || len(out) >= avV7MaxEvidence {
			return
		}
		for _, x := range out {
			if x == s {
				return
			}
		}
		out = append(out, s)
	}
	if rule != "" {
		add("rule: " + rule)
	}
	add(detail)
	for _, x := range extra {
		add(x)
	}
	return out
}

func avV7Snippet(source []byte, hint string) string {
	if s := avV7Sanitize(hint, avV7MaxSnippetLen); s != "" {
		return s
	}
	if len(source) == 0 {
		return ""
	}
	markers := []string{
		"EICAR-STANDARD-ANTIVIRUS-TEST-FILE",
		"X5O!P%@AP[4",
		"powershell", "pwsh", "cmd.exe", "FromBase64String", "Invoke-Expression",
		"WScript.Shell", "CreateObject", "AutoOpen", "mimikatz", "VirtualAlloc",
		"LoadLibrary", "/JavaScript", "/OpenAction", "/Launch", "eval(",
	}
	lower := bytes.ToLower(source)
	for _, m := range markers {
		idx := bytes.Index(lower, []byte(strings.ToLower(m)))
		if idx < 0 {
			continue
		}
		start := idx
		for start > 0 && idx-start < 80 && source[start-1] != '\n' && source[start-1] != '\r' {
			start--
		}
		end := idx + len(m)
		for end < len(source) && end-start < 240 && source[end] != '\n' && source[end] != '\r' {
			end++
		}
		if s := avV7Sanitize(string(source[start:end]), avV7MaxSnippetLen); s != "" {
			return s
		}
	}
	// Text-like content: a short printable first line is a useful bounded
	// snippet for scripts and documents. Binary data is left without a snippet.
	sample := source
	if len(sample) > 512 {
		sample = sample[:512]
	}
	printable := 0
	for _, c := range sample {
		if c == '\n' || c == '\r' || c == '\t' || (c >= 0x20 && c < 0x7f) {
			printable++
		}
	}
	if len(sample) > 0 && printable*100/len(sample) >= 85 {
		line := string(sample)
		if i := strings.IndexAny(line, "\r\n"); i >= 0 {
			line = line[:i]
		}
		return avV7Sanitize(line, avV7MaxSnippetLen)
	}
	return ""
}

func (a *avRun) attachFindingEvidence(f *avFinding, source []byte, meta avFindingMeta) {
	f.RuleID = f.Rule
	f.Evidence = avV7Evidence(f.Rule, f.Detail, meta.Evidence)
	f.Snippet = avV7Snippet(source, meta.Snippet)
}
