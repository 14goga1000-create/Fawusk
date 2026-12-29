package av

import (
	"engine/v2/av/internal/compat"
	"engine/v2/internal/contextx"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/iox"
	"engine/v2/internal/pathx"
	"engine/v2/internal/strx"
	"engine/v2/internal/timex"
)

func (e *Engine) ScanReader(ctx contextx.Context, in InputReader) (Report, error) {
	start := timex.Now()
	if ctx == nil {
		ctx = contextx.Background()
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	if in.Reader == nil {
		in.Reader = iox.NewReader(nil)
	}
	if in.Size > 0 && uint64(in.Size) > e.opts.MaxBytes {
		return Report{}, fmtx.Errorf("%w: input exceeds MaxBytes", ErrLimit)
	}
	name := in.Name
	if name == "" {
		name = "input"
	}
	ext := strx.ToLower(pathx.Ext(name))
	isScript := avScriptLanguage(ext) != ""
	sampleCap := e.opts.SampleLimit
	var sample []byte
	pooledSample := false
	if in.Size > 0 && in.Size <= int64(sampleCap) {
		sample = make([]byte, 0, int(in.Size))
	} else if in.Size > int64(sampleCap) {
		sample = avBorrowSample(sampleCap)
		pooledSample = true
	}
	defer func() {
		if pooledSample {
			avReturnSample(sample, sampleCap)
		}
	}()
	sum := compat.NewSHA256()
	var buf []byte
	pooledBuf := false
	if in.Size > 0 && in.Size < avChunkSize {
		buf = make([]byte, int(in.Size))
	} else {
		buf = avBorrowReadBuf()
		pooledBuf = true
	}
	defer func() {
		if pooledBuf {
			avReturnReadBuf(buf)
		}
	}()
	run := &avRun{ctx: ctx, v2Analyses: make(map[string]*avFileAnalysis), v2Started: start, maxFindings: e.opts.MaxFindings}
	st := newSigStream(e.db)
	cs := &avCtxStream{name: name, ext: ext, isScript: isScript}
	total := uint64(0)
	emptyReads := 0
	for {
		if err := ctx.Err(); err != nil {
			return Report{}, err
		}
		n, err := in.Reader.Read(buf)
		if n == 0 && err == nil {
			emptyReads++
			if emptyReads >= 100 {
				return Report{}, iox.ErrNoProgress
			}
			continue
		}
		emptyReads = 0
		if n > 0 {
			total += uint64(n)
			if total > e.opts.MaxBytes {
				return Report{}, fmtx.Errorf("%w: input exceeds MaxBytes", ErrLimit)
			}
			chunk := buf[:n]
			_, _ = sum.Write(chunk)
			if len(sample) < sampleCap {
				take := n
				if len(sample)+take > sampleCap {
					take = sampleCap - len(sample)
				}
				sample = append(sample, chunk[:take]...)
			}
			st.feed(e.db, chunk)
			if !cs.decided {
				k, _ := detectKind(name, sample)
				cs.active = isScript || k == "text"
				cs.decided = true
			}
			if cs.active {
				if e2 := cs.feed(ctx, chunk); e2 != nil {
					return Report{}, e2
				}
			}
		}
		if err == iox.EOF {
			break
		}
		if err != nil {
			return Report{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	run.source = sample
	if err := cs.finish(ctx, run); err != nil {
		return Report{}, err
	}
	full := total <= uint64(sampleCap)
	kind, _ := detectKind(name, sample)
	for i := range e.db.entries {
		en := &e.db.entries[i]
		if en.sig.Scope == "nested" {
			continue
		}
		hit := false
		if full {
			hit = en.match(sample)
		} else if i < len(st.hits) {
			hit = st.hits[i]
		}
		if !hit {
			continue
		}
		rule := "KNOWN_SIGNATURE"
		if en.sig.Classification == "test" {
			rule = "KNOWN_TEST_SIGNATURE"
		}
		sev := "high"
		if en.sig.Severity != "" {
			sev = en.sig.Severity
		}
		desc := en.sig.Description
		if desc == "" {
			desc = en.sig.ID
		}
		run.addWithMeta(sev, rule, name, en.sig.ID+": "+desc, en.sig.Classification, 100, avFindingMeta{Confidence: en.sig.Confidence, Tags: en.sig.Tags, Evidence: []string{en.sig.ID}})
	}
	an := run.runV2Analyzers(name, sample, full, ext, kind, nil, 0)
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	score := run.malware + run.test + run.review
	state, verdict := "clear", "NO POSITIVE MALWARE INDICATORS"
	if run.malware > 0 {
		state, verdict = "blocked", "MALWARE DETECTED"
	} else if run.test > 0 {
		state, verdict = "test", "TEST SIGNATURE DETECTED"
	} else if run.review > 0 {
		state, verdict = "review", "REVIEW REQUIRED"
	}
	findings := run.result.Findings
	if findings == nil {
		findings = []Finding{}
	}
	sigHits, heurHits := 0, 0
	for _, f := range findings {
		if f.Rule == "KNOWN_SIGNATURE" || f.Rule == "KNOWN_TEST_SIGNATURE" {
			sigHits++
		} else if f.Points > 0 {
			heurHits++
		}
	}
	cov := Coverage{Status: "full", BytesTotal: total, BytesAnalyzed: total, FilesTotal: 1, FilesFull: 1}
	shaHex := compat.HexEncode(sum.Sum(nil))
	stats := &avResultStats{Files: 1, Bytes: total, Findings: len(findings), SignatureHits: sigHits, HeuristicHits: heurHits, DecodedStages: run.v2Stages, DurationMS: timex.Since(start).Milliseconds()}
	file := File{Path: name, Size: total, SHA256: shaHex, Format: kind, State: state, Entry: "", ContainerFormat: "file", ScanComplete: true, Verdict: verdict, Complete: true, Coverage: cov, Analysis: an}
	rep := Report{
		Engine: EngineName, Version: PackageVersion, ReportVersion: ReportVersion,
		EngineVersion: EngineVersion, RulesetVersion: RulesetVersion,
		Verdict: verdict, State: state, ArchiveSHA256: shaHex, ArchiveSize: int64(total),
		ContainerFormat: "file", ScanScope: "all_entries", IntegrityOK: true, ReportTruncated: false,
		Score: score, MalwareSignal: run.malware, TestSignal: run.test, ReviewSignal: run.review,
		Complete: true, ScanComplete: true, CheckedAt: start.UTC().Format(timex.RFC3339),
		Findings: findings, Files: []File{file}, Coverage: cov, Stats: stats,
		Limitations: []string{
			"Static bounded heuristics only: no code execution, cloud reputation, sandbox or third-party libraries.",
			"Deep analysis uses the sample prefix (16 MiB default); streaming hashing, signatures and context cover the full input.",
			"File/path allowlists are not used; unknown threats and unsupported container formats can evade detection.",
		},
	}
	return rep, nil
}
