package av

import (
	"engine/v2/internal/bytex"
	"engine/v2/internal/contextx"
	"engine/v2/internal/strx"
)

type avCtxStream struct {
	name     string
	ext      string
	isScript bool
	active   bool
	decided  bool
	strong   bool
	dl, ul   bool
	evidence []string
	line     []byte
	low      []byte
	skip     bool
	lines    int
}

func (c *avCtxStream) processLine(ctx contextx.Context, line []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(line) > 1<<20 {
		line = line[:1<<20]
	}
	if len(line) == 0 {
		return nil
	}
	pre := avRulePrefilterAC != nil
	var mask uint64
	if pre {
		mask = avRulePrefilterAC.scanLineMask(line, true)
		if mask == 0 {
			return nil
		}
	}
	if len(c.low) < len(line) {
		if cap(c.low) >= len(line) {
			c.low = c.low[:len(line)]
		} else {
			c.low = make([]byte, len(line))
		}
	} else {
		c.low = c.low[:len(line)]
	}
	low := c.low
	for i, b := range line {
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		low[i] = b
	}
	for ri := range avTextCmdRules {
		if pre && len(avTextCmdRules[ri].any) > 0 && mask&(uint64(1)<<uint(ri)) == 0 {
			continue
		}
		if _, ok := avTextCmdRules[ri].match(low); ok {
			c.strong = true
			c.evidence = append(c.evidence, avTextCmdRules[ri].terms...)
		}
	}
	if c.isScript {
		if (!pre || mask&(uint64(1)<<avPrefilterBitDownload) != 0) && avScriptDownloadMatch(low) {
			c.dl = true
		}
		if (!pre || mask&(uint64(1)<<avPrefilterBitHTTP) != 0) && avURLMatch(low) {
			c.ul = true
		}
	}
	return nil
}

func (c *avCtxStream) feed(ctx contextx.Context, chunk []byte) error {
	if !c.active || len(chunk) == 0 {
		return nil
	}
	for len(chunk) > 0 {
		if c.lines&1023 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		i := bytex.IndexByte(chunk, '\n')
		hasNL := i >= 0
		var seg []byte
		if hasNL {
			seg = chunk[:i]
			chunk = chunk[i+1:]
		} else {
			seg = chunk
			chunk = nil
		}
		if !c.skip {
			if len(c.line)+len(seg) > 1<<20 {
				rem := (1 << 20) - len(c.line)
				if rem > 0 {
					c.line = append(c.line, seg[:rem]...)
				}
				c.skip = true
			} else {
				c.line = append(c.line, seg...)
			}
		}
		if hasNL {
			c.lines++
			if !c.skip && len(c.line) > 0 {
				if err := c.processLine(ctx, c.line); err != nil {
					return err
				}
			}
			c.line = c.line[:0]
			c.skip = false
		}
	}
	return nil
}

func (c *avCtxStream) finish(ctx contextx.Context, a *avRun) error {
	if !c.active {
		return nil
	}
	if len(c.line) > 0 && !c.skip {
		c.lines++
		if err := c.processLine(ctx, c.line); err != nil {
			return err
		}
	}
	if c.isScript && c.dl && c.ul {
		c.strong = true
		c.evidence = append(c.evidence, "remote-download")
	}
	if !c.strong {
		return nil
	}
	ev := avUniqueStrings(c.evidence)
	if len(ev) > 8 {
		ev = ev[:8]
	}
	detail := "high-risk command indicators: " + strx.Join(ev, ", ")
	if c.isScript {
		a.addWithMeta("high", "SCRIPT_CAPABILITY", c.name, detail, "malware", 45, avFindingMeta{Confidence: "high", Tags: []string{"script", "engine/internal/contextx", "lawo-av"}, Evidence: ev})
	} else if c.ext != ".md" && c.ext != ".go" {
		a.addWithMeta("medium", "HIGH_RISK_TEXT", c.name, detail, "review", 30, avFindingMeta{Confidence: "medium", Tags: []string{"text", "engine/internal/contextx", "lawo-av"}, Evidence: ev})
	}
	return nil
}
