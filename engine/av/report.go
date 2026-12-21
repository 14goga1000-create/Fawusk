package av

type Report struct {
	Engine          string         `json:"engine"`
	Version         string         `json:"version"`
	ReportVersion   int            `json:"report_version,omitempty"`
	EngineVersion   string         `json:"engine_version,omitempty"`
	RulesetVersion  string         `json:"ruleset_version,omitempty"`
	Verdict         string         `json:"verdict"`
	State           string         `json:"state,omitempty"`
	ArchiveSHA256   string         `json:"archive_sha256"`
	ArchiveSize     int64          `json:"archive_size"`
	ContainerFormat string         `json:"container_format"`
	FormatVersion   int            `json:"format_version,omitempty"`
	ScanScope       string         `json:"scan_scope"`
	IntegrityOK     bool           `json:"outer_integrity_ok"`
	UserOverride    bool           `json:"user_override"`
	OverrideAt      string         `json:"override_at,omitempty"`
	ReportTruncated bool           `json:"report_truncated"`
	Score           int            `json:"score"`
	MalwareSignal   int            `json:"malware_signal_score"`
	TestSignal      int            `json:"test_signal_score"`
	ReviewSignal    int            `json:"review_signal_score"`
	Complete        bool           `json:"complete"`
	ScanComplete    bool           `json:"scan_complete"`
	CheckedAt       string         `json:"checked_at"`
	Findings        []Finding      `json:"findings"`
	Files           []File         `json:"files"`
	Coverage        Coverage       `json:"coverage"`
	Stats           *avResultStats `json:"stats,omitempty"`
	Limitations     []string       `json:"limitations"`
}
