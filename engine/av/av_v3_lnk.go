package av

import (
	"engine/v2/internal/bytex"
	"engine/v2/internal/pathx"
	"engine/v2/internal/strx"
)

var avLNKCLSID = [16]byte{0x01, 0x14, 0x02, 0x00, 0x00, 0x00, 0x00, 0x00, 0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}

func avV3AnalyzeLNK(a *avRun, name string, b []byte, an *avFileAnalysis) {
	ext := strx.ToLower(pathx.Ext(name))
	isLNK := ext == ".lnk" || (len(b) >= 20 && bytex.Equal(b[4:20], avLNKCLSID[:]))
	if !isLNK || len(b) < 20 || !bytex.Equal(b[4:20], avLNKCLSID[:]) {
		return
	}
	var sb strx.Builder
	count := 0
	for i := 0; i < len(b); {
		if b[i] >= 0x20 && b[i] < 0x7f {
			j := i
			for j < len(b) && b[j] >= 0x20 && b[j] < 0x7f {
				j++
			}
			if j-i >= 4 {
				sb.Write(b[i:j])
				sb.WriteByte('\n')
				count++
			}
			i = j
			continue
		}
		i++
	}
	for i := 0; i+1 < len(b); {
		if b[i] >= 0x20 && b[i] < 0x7f && b[i+1] == 0 {
			j := i
			for j+1 < len(b) && b[j] >= 0x20 && b[j] < 0x7f && b[j+1] == 0 {
				j += 2
			}
			if (j-i)/2 >= 4 {
				for k := i; k < j; k += 2 {
					sb.WriteByte(b[k])
				}
				sb.WriteByte('\n')
				count++
			}
			i = j
			continue
		}
		i++
	}
	text := strx.ToLower(sb.String())
	keys := []struct{ name, needle string }{
		{"powershell", "powershell"}, {"mshta", "mshta"}, {"certutil", "certutil"},
		{"bitsadmin", "bitsadmin"}, {"wscript", "wscript"}, {"cscript", "cscript"},
		{"rundll32", "rundll32"}, {"regsvr32", "regsvr32"}, {"cmd", "cmd.exe"},
		{"cmd-exec", "cmd /c"}, {"wmic", "wmic"}, {"schtasks", "schtasks"},
	}
	l := &avLNKAnalysis{Valid: true, PrintableStrings: count}
	for _, k := range keys {
		if strx.Contains(text, k.needle) {
			l.Signals = append(l.Signals, k.name)
		}
	}
	if v3 := avV3Ensure(an); v3 != nil {
		v3.LNK = l
	}
	if len(l.Signals) > 0 {
		a.addWithMeta("medium", "LNK_SUSPICIOUS_COMMAND", name,
			"Windows shortcut references suspicious command indicators: "+strx.Join(l.Signals, ", "),
			"review", 35, avFindingMeta{Confidence: "medium", Stage: "lnk", Tags: []string{"v3", "lnk", "command"}})
	}
}
