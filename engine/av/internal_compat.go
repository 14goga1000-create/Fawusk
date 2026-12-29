package av

import (
	"engine/v2/internal/contextx"
	"engine/v2/internal/timex"
)

const (
	avSampleLimit = 16 << 20
	avChunkSize   = 1 << 20
)

type avFile = File
type avFinding = Finding

type avResult struct {
	Files    []avFile
	Findings []avFinding
}

type avStream struct{}

func (a *avRun) addWithMeta(severity, rule, p, detail, category string, points int, meta avFindingMeta) {
	if a.maxFindings > 0 && len(a.result.Findings) >= a.maxFindings {
		return
	}
	f := avFinding{
		Severity: severity, Rule: rule, Path: p, Detail: detail, Category: category, Points: points,
		Confidence: meta.Confidence, Stage: meta.Stage, Tags: meta.Tags,
	}
	a.attachFindingEvidence(&f, a.source, meta)
	a.result.Findings = append(a.result.Findings, f)
	switch category {
	case "malware":
		a.malware += points
	case "test":
		a.test += points
	default:
		a.review += points
	}
}

type avRun struct {
	source      []byte
	ctx         contextx.Context
	result      avResult
	v2Analyses  map[string]*avFileAnalysis
	v2Stages    int
	v2Started   timex.Time
	malware     int
	test        int
	review      int
	maxFindings int
}

func (a *avRun) stopCtx() bool {
	return a != nil && a.ctx != nil && a.ctx.Err() != nil
}

func minU64(a, b uint64) uint64 {
	if a < b {
		return a
	}
	return b
}
