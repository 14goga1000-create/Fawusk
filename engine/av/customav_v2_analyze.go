package av

// runV2Analyzers fills the additive v2 per-file analysis and runs the bounded
// static detectors introduced in v2. All analysis is prefix/sample bounded
// (first 16 MiB of the file, or the whole file when it fits); streaming byte
// rules and coverage invariants are unchanged.
// avStreamThreshold is normally the 16 MiB sample limit. Tests may lower it
// temporarily to force the streaming matcher on small fixtures and compare
// its results with the single-buffer path.
var avStreamThreshold uint64 = avSampleLimit

func (a *avRun) runV2Analyzers(name string, b []byte, full bool, ext, kind string, s *avStream, depth int) *avFileAnalysis {
	if a != nil && len(b) > 0 {
		a.source = b
	}
	if len(b) == 0 && kind == "text" {
		return nil
	}
	scope := "sample_16m"
	if full {
		scope = "full"
	}
	if len(b) == 0 {
		scope = ""
	}
	an := &avFileAnalysis{EntropyBits: avShannonEntropy(b), EntropyScope: scope}
	avV3Ensure(an)
	if len(b) > 0 {
		if lang := avScriptLanguage(ext); lang != "" {
			if sa, _ := a.analyzeScriptsV2(name, b, ext); sa != nil {
				an.Scripts = sa
				a.v2Stages += sa.Stages
			}
			avV41AnalyzeScript(a, name, lang, b)
			avV41AnalyzeScript2(a, name, lang, b)
			avV51AnalyzeScript(a, name, lang, b)
			avV52AnalyzeScript(a, name, lang, b)
			avV6AnalyzeScript(a, name, lang, b)
			avV6AnalyzeScript2(a, name, lang, b)
			avV8AnalyzeScript(a, name, lang, b)
			avV8AnalyzeScript2(a, name, lang, b)
			avV8AnalyzeScript3(a, name, lang, b)
			avV8AnalyzeScript4(a, name, lang, b)
		}
		if kind == "pe" {
			avAnalyzePEv2(a, name, b, an)
			if an.PE != nil && !an.PE.Signed {
				avV6AnalyzePE(a, name, b)
				avV6AnalyzePE2(a, name, b)
				avV8AnalyzePE(a, name, b)
				avV8AnalyzePE2(a, name, b)
			}
		}
		if kind == "elf" {
			avAnalyzeELFv2(a, name, b, an)
			avV6AnalyzeELF(a, name, b)
		}
		if kind == "pdf" {
			avAnalyzePDFv2(a, name, b, an)
		}
		if avV2OfficeExt(ext) {
			avAnalyzeOfficeV2(a, name, b, ext, an)
			avV6AnalyzeOffice(a, name, b)
		}
		if v3 := avV3Ensure(an); v3 != nil {
			v3.MaxWindowEntropy, v3.HighEntropyRatio = avV3EntropyWindows(b)
			avV3AnalyzeLNK(a, name, b, an)
		}
		avV3Profile(an)
	}
	return an
}
