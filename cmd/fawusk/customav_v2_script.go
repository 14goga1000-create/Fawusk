package main

import (
	"regexp"
)

const (
	avV2MaxStages       = 3
	avV2MaxStageBytes   = 2 << 20
	avV2MaxDecodedTotal = 4 << 20
	avV2MaxBlobs        = 48
)

var (
	avV2PSEncRe    = regexp.MustCompile(`(?i)(?:-encodedcommand|-enc|-ec|-e)\s+["']?([A-Za-z0-9+/]{12,}={0,2})`)
	avV2FromB64Re  = regexp.MustCompile(`(?i)frombase64string\s*\(\s*['"]([A-Za-z0-9+/]{12,}={0,2})['"]`)
	avV2B64BlobRe  = regexp.MustCompile(`[A-Za-z0-9+/]{32,}={0,2}`)
	avV2FromCharRe = regexp.MustCompile(`(?i)fromcharcode\s*\(([0-9,\s]{10,})\)`)
	avV2HexEscRe   = regexp.MustCompile(`(?:\\x[0-9a-fA-F]{2}){8,}`)
	avV2PctEscRe   = regexp.MustCompile(`(?:%u[0-9a-fA-F]{4}){4,}|(?:%[0-9a-fA-F]{2}){8,}`)
	avV2ChrSeqRe   = regexp.MustCompile(`(?i)chr\s*\(\s*(?:&?h[0-9a-f]+|\d+)\s*\)(?:\s*[&+]\s*chr\s*\(\s*(?:&?h[0-9a-f]+|\d+)\s*\)){3,}`)
	avV2StrRevRe   = regexp.MustCompile(`(?i)strreverse\s*\(\s*["']([^"']{4,512})["']\s*\)`)
)

const (
	siEnc = iota
	siFrom64
	siBase64
	siAtob
	siUnescape
	siFromChar
	siStrRev
	siChr
	siExec
	siCount
)

type avV2Stage struct {
	encoding string
	text     []byte
	depth    int
}

var avScriptIndicatorAC *avAC

func avInitScriptIndicators() {
	kws := [][]string{
		{"encodedcommand", "-enc", "-ec"},
		{"frombase64string"},
		{"base64"},
		{"atob"},
		{"unescape("},
		{"fromcharcode"},
		{"strreverse"},
		{"chr("},
		{"eval(", "execute", "executeglobal", "invoke-expression", "iex ", "iex(", "iex\"", "iex'"},
	}
	var pats [][]byte
	var ids []int32
	for id, list := range kws {
		for _, kw := range list {
			pats = append(pats, []byte(kw))
			ids = append(ids, int32(id))
		}
	}
	avScriptIndicatorAC = avBuildAC(pats, ids)
}

func init() { avInitScriptIndicators() }

func avScriptLanguage(ext string) string {
	switch ext {
	case ".ps1":
		return "powershell"
	case ".js", ".jse", ".hta", ".wsf":
		return "javascript"
	case ".vbs", ".vbe":
		return "vbscript"
	case ".bat", ".cmd":
		return "batch"
	case ".sh":
		return "shell"
	}
	return ""
}

func avV2ScriptIndicators(b []byte) ([]bool, bool) {
	flags := make([]bool, siCount)
	if avScriptIndicatorAC == nil {
		return flags, false
	}
	st := int32(0)
	avScriptIndicatorAC.feedFlags(&st, b, flags)
	any := false
	for _, f := range flags {
		any = any || f
	}
	return flags, any
}
