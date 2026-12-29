package av

import (
	"engine/v2/internal/mathx"
	"engine/v2/internal/timex"
)

// CustomAV v2 report schema constants. v2 is additive: existing root, file,
// finding and coverage fields keep their names, types and invariants; v1
// reports without report_version decode with ReportVersion == 0.
const (
	avReportVersion  = 2
	avEngineVersion  = "customav-v2/iter1"
	avRulesetVersion = "2"
)

type avResultStats struct {
	Files         int    `json:"files"`
	Bytes         uint64 `json:"bytes"`
	Findings      int    `json:"findings"`
	SignatureHits int    `json:"signature_hits"`
	HeuristicHits int    `json:"heuristic_hits"`
	DecodedStages int    `json:"decoded_stages,omitempty"`
	DurationMS    int64  `json:"duration_ms"`
}

type avFindingMeta struct {
	Confidence string
	Stage      string
	Tags       []string
	Evidence   []string
	Snippet    string
}

type avPEAnalysis struct {
	Machine           string   `json:"machine,omitempty"`
	Sections          int      `json:"sections"`
	Imports           int      `json:"imports"`
	Exports           int      `json:"exports,omitempty"`
	MaxSectionEntropy float64  `json:"max_section_entropy,omitempty"`
	RWX               bool     `json:"rwx,omitempty"`
	OverlayBytes      int      `json:"overlay_bytes,omitempty"`
	Packed            bool     `json:"packed,omitempty"`
	Signals           []string `json:"signals,omitempty"`
	SuspiciousImports []string `json:"suspicious_imports,omitempty"`
	ResourceEntropy   float64  `json:"resource_entropy,omitempty"`
	TLS               bool     `json:"tls,omitempty"`
	Signed            bool     `json:"signed,omitempty"`
	DotNet            bool     `json:"dotnet,omitempty"`
	Anomalies         []string `json:"anomalies,omitempty"`
}

type avELFAnalysis struct {
	Class        string   `json:"class,omitempty"`
	Machine      string   `json:"machine,omitempty"`
	Segments     int      `json:"segments,omitempty"`
	Sections     int      `json:"sections,omitempty"`
	RWX          bool     `json:"rwx,omitempty"`
	Interp       string   `json:"interp,omitempty"`
	OverlayBytes int      `json:"overlay_bytes,omitempty"`
	Packed       bool     `json:"packed,omitempty"`
	Signals      []string `json:"signals,omitempty"`
}

type avPDFAnalysis struct {
	Objects       int      `json:"objects,omitempty"`
	Streams       int      `json:"streams,omitempty"`
	JavaScript    bool     `json:"javascript,omitempty"`
	OpenAction    bool     `json:"open_action,omitempty"`
	Launch        bool     `json:"launch,omitempty"`
	EmbeddedFiles int      `json:"embedded_files,omitempty"`
	XFA           bool     `json:"xfa,omitempty"`
	DecodedStream int      `json:"decoded_streams,omitempty"`
	ObfuscatedJS  bool     `json:"obfuscated_javascript,omitempty"`
	Signals       []string `json:"signals,omitempty"`
}

type avOfficeAnalysis struct {
	Kind            string   `json:"kind,omitempty"`
	Macros          bool     `json:"macros,omitempty"`
	AutoExec        bool     `json:"auto_exec,omitempty"`
	ExternalTargets int      `json:"external_targets,omitempty"`
	EmbeddedObjects int      `json:"embedded_objects,omitempty"`
	ActiveX         bool     `json:"activex,omitempty"`
	SuspiciousCalls []string `json:"suspicious_calls,omitempty"`
	Signals         []string `json:"signals,omitempty"`
}

type avScriptAnalysis struct {
	Language     string   `json:"language,omitempty"`
	EncodedBlobs int      `json:"encoded_blobs,omitempty"`
	Stages       int      `json:"decoded_stages,omitempty"`
	DecodedBytes int      `json:"decoded_bytes,omitempty"`
	Truncated    bool     `json:"truncated,omitempty"`
	Encodings    []string `json:"encodings,omitempty"`
	Suspicious   []string `json:"suspicious_terms,omitempty"`
	StageSHA256  []string `json:"stage_sha256,omitempty"`
}

type avFileAnalysis struct {
	EntropyBits  float64           `json:"entropy_bits"`
	EntropyScope string            `json:"entropy_scope,omitempty"`
	Packed       bool              `json:"packed,omitempty"`
	Signals      []string          `json:"signals,omitempty"`
	PE           *avPEAnalysis     `json:"pe,omitempty"`
	ELF          *avELFAnalysis    `json:"elf,omitempty"`
	PDF          *avPDFAnalysis    `json:"pdf,omitempty"`
	Office       *avOfficeAnalysis `json:"office,omitempty"`
	Scripts      *avScriptAnalysis `json:"scripts,omitempty"`
	V3           *avV3Analysis     `json:"v3,omitempty"`
}

func avShannonEntropy(b []byte) float64 {
	if len(b) == 0 {
		return 0
	}
	var counts [256]uint32
	for _, c := range b {
		counts[c]++
	}
	n := float64(len(b))
	var e float64
	for _, c := range counts {
		if c == 0 {
			continue
		}
		p := float64(c) / n
		e -= p * mathx.Log2(p)
	}
	return mathx.Round(e*10000) / 10000
}

func avAddSignal(list []string, sig string) []string {
	for _, old := range list {
		if old == sig {
			return list
		}
	}
	return append(list, sig)
}

func (a *avRun) setAnalysis(name string, an *avFileAnalysis) {
	if an == nil {
		return
	}
	if a.v2Analyses == nil {
		a.v2Analyses = map[string]*avFileAnalysis{}
	}
	a.v2Analyses[name] = an
}

func (a *avRun) takeAnalysis(name string) *avFileAnalysis {
	if a.v2Analyses == nil {
		return nil
	}
	an := a.v2Analyses[name]
	delete(a.v2Analyses, name)
	return an
}

func (a *avRun) computeV2Stats() *avResultStats {
	st := &avResultStats{Files: len(a.result.Files), Findings: len(a.result.Findings), DecodedStages: a.v2Stages}
	for _, f := range a.result.Files {
		st.Bytes += f.Size
	}
	for _, f := range a.result.Findings {
		if f.Rule == "KNOWN_SIGNATURE" || f.Rule == "KNOWN_TEST_SIGNATURE" {
			st.SignatureHits++
		} else if f.Points > 0 {
			st.HeuristicHits++
		}
	}
	if !a.v2Started.IsZero() {
		st.DurationMS = timex.Since(a.v2Started).Milliseconds()
	}
	return st
}
