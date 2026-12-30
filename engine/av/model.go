package av

// Package av is the library-independent antivirus engine built on lawo
// (stdlib + optional lawo/archive only; no third-party libraries and no
// Fawusk imports).

const (
	PackageVersion  = "4.1.0"
	EngineName      = "LawoAV"
	ReportVersion   = 2
	EngineVersion   = "lawo-av/4.1.0"
	RulesetVersion  = "2"
	MaxSampleBytes  = 16 << 20
	MaxStreamChunks = 1 << 20
)

type Finding struct {
	Severity   string   `json:"severity"`
	Rule       string   `json:"rule"`
	Path       string   `json:"path"`
	Detail     string   `json:"detail"`
	Category   string   `json:"category"`
	Points     int      `json:"points"`
	Confidence string   `json:"confidence,omitempty"`
	Stage      string   `json:"stage,omitempty"`
	Tags       []string `json:"tags,omitempty"`
	RuleID     string   `json:"rule_id,omitempty"`
	Evidence   []string `json:"evidence,omitempty"`
	Snippet    string   `json:"snippet,omitempty"`
}

type Coverage struct {
	Status        string         `json:"status"`
	BytesTotal    uint64         `json:"bytes_total"`
	BytesAnalyzed uint64         `json:"bytes_analyzed"`
	FilesTotal    int            `json:"files_total"`
	FilesFull     int            `json:"files_full"`
	FilesPartial  int            `json:"files_partial"`
	FilesNone     int            `json:"files_none"`
	SkippedTypes  map[string]int `json:"skipped_types,omitempty"`
}

type File struct {
	Path            string          `json:"path"`
	Size            uint64          `json:"size"`
	SHA256          string          `json:"sha256"`
	Format          string          `json:"format"`
	State           string          `json:"state"`
	Entry           string          `json:"entry"`
	ContainerFormat string          `json:"container_format"`
	ScanComplete    bool            `json:"scan_complete"`
	Verdict         string          `json:"verdict"`
	Complete        bool            `json:"complete"`
	Coverage        Coverage        `json:"coverage"`
	Analysis        *avFileAnalysis `json:"analysis,omitempty"`
}
