package av

import (
	"engine/v2/internal/contextx"
	"engine/v2/internal/iox"
	"engine/v2/internal/sys"
	"engine/v2/internal/timex"

	"engine/v2/archive"
	faweng "engine/v2/internal/faweng"
)

func aggregateReports(start timex.Time, container, archivePath string, reps []Report) Report {
	if len(reps) == 0 {
		return Report{
			Engine: EngineName, Version: PackageVersion, ReportVersion: ReportVersion,
			EngineVersion: EngineVersion, RulesetVersion: RulesetVersion,
			Verdict: "NO POSITIVE MALWARE INDICATORS", State: "clear",
			ArchiveSize: 0, ContainerFormat: container, ScanScope: "all_entries",
			IntegrityOK: true, Complete: true, ScanComplete: true,
			CheckedAt: start.UTC().Format(timex.RFC3339),
			Findings:  []Finding{}, Files: []File{},
			Coverage: Coverage{Status: "full", FilesTotal: 0, FilesFull: 0},
			Stats:    &avResultStats{DurationMS: timex.Since(start).Milliseconds()},
		}
	}
	var malware, test, review, sigHits, heurHits, stages int
	findings := []Finding{}
	files := []File{}
	cov := Coverage{Status: "full"}
	for _, r := range reps {
		malware += r.MalwareSignal
		test += r.TestSignal
		review += r.ReviewSignal
		findings = append(findings, r.Findings...)
		files = append(files, r.Files...)
		if r.Stats != nil {
			sigHits += r.Stats.SignatureHits
			heurHits += r.Stats.HeuristicHits
			stages += r.Stats.DecodedStages
		}
		cov.BytesTotal += r.Coverage.BytesTotal
		cov.BytesAnalyzed += r.Coverage.BytesAnalyzed
		cov.FilesTotal += r.Coverage.FilesTotal
		cov.FilesFull += r.Coverage.FilesFull
		cov.FilesPartial += r.Coverage.FilesPartial
		cov.FilesNone += r.Coverage.FilesNone
	}
	score := malware + test + review
	state, verdict := "clear", "NO POSITIVE MALWARE INDICATORS"
	if malware > 0 {
		state, verdict = "blocked", "MALWARE DETECTED"
	} else if test > 0 {
		state, verdict = "test", "TEST SIGNATURE DETECTED"
	} else if review > 0 {
		state, verdict = "review", "REVIEW REQUIRED"
	}
	return Report{
		Engine: EngineName, Version: PackageVersion, ReportVersion: ReportVersion,
		EngineVersion: EngineVersion, RulesetVersion: RulesetVersion,
		Verdict: verdict, State: state, ArchiveSize: 0, ContainerFormat: container,
		ScanScope: "all_entries", IntegrityOK: true, Complete: true, ScanComplete: true,
		CheckedAt: start.UTC().Format(timex.RFC3339), Score: score,
		MalwareSignal: malware, TestSignal: test, ReviewSignal: review,
		Findings: findings, Files: files, Coverage: cov,
		Stats: &avResultStats{Files: len(files), Bytes: cov.BytesTotal, Findings: len(findings),
			SignatureHits: sigHits, HeuristicHits: heurHits, DecodedStages: stages,
			DurationMS: timex.Since(start).Milliseconds()},
		Limitations: reps[0].Limitations,
	}
}
func (e *Engine) ScanFAWARC(ctx contextx.Context, path string, opts Options) (Report, error) {
	start := timex.Now()
	if ctx == nil {
		ctx = contextx.Background()
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	a, err := archive.Open(path)
	if err != nil {
		return Report{}, err
	}
	defer a.Close()
	var reps []Report
	for _, en := range a.Entries() {
		if en.IsDir {
			continue
		}
		pr, pw := iox.Pipe()
		wch := make(chan error, 1)
		go func(p string) {
			werr := a.WriteEntryContext(ctx, pw, p)
			_ = pw.CloseWithError(werr)
			wch <- werr
		}(en.Path)
		rep, err := e.ScanReader(ctx, InputReader{Name: en.Path, Reader: pr, Size: int64(en.Size)})
		_ = pr.Close()
		werr := <-wch
		if err != nil {
			return Report{}, err
		}
		if werr != nil {
			return Report{}, werr
		}
		reps = append(reps, rep)
	}
	rep := aggregateReports(start, "FAWARC01", path, reps)
	if st, err := sys.Stat(path); err == nil {
		rep.ArchiveSize = st.Size()
	}
	return rep, nil
}

func (e *Engine) ScanFAWENG(ctx contextx.Context, path string, opts Options) (Report, error) {
	start := timex.Now()
	if ctx == nil {
		ctx = contextx.Background()
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	f, err := sys.Open(path)
	if err != nil {
		return Report{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Report{}, err
	}
	idx, err := faweng.OpenIndexedContext(ctx, f, st.Size())
	if err != nil {
		return Report{}, err
	}
	pr, pw := iox.Pipe()
	wch := make(chan error, 1)
	go func() {
		_, werr := idx.ReadAllContext(ctx, pw)
		_ = pw.CloseWithError(werr)
		wch <- werr
	}()
	rep, err := e.ScanReader(ctx, InputReader{Name: path, Reader: pr, Size: int64(idx.TotalRaw())})
	_ = pr.Close()
	werr := <-wch
	if err != nil {
		return Report{}, err
	}
	if werr != nil {
		return Report{}, werr
	}
	rep.ContainerFormat = "FAWENG01"
	rep.ArchiveSize = st.Size()
	if len(rep.Files) > 0 {
		rep.ArchiveSHA256 = rep.Files[0].SHA256
	}
	rep.CheckedAt = start.UTC().Format(timex.RFC3339)
	if rep.Stats != nil {
		rep.Stats.DurationMS = timex.Since(start).Milliseconds()
	}
	return rep, nil
}

func ScanFAWARC(ctx contextx.Context, path string, opts Options) (Report, error) {
	return NewEngine(opts).ScanFAWARC(ctx, path, opts)
}

func ScanFAWENG(ctx contextx.Context, path string, opts Options) (Report, error) {
	return NewEngine(opts).ScanFAWENG(ctx, path, opts)
}
