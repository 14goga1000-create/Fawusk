package main

// Native bounded port of the user-supplied CustomAV 0.5 static rules.
// Reference files remain in reference/customav; no target is executed.
import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fawusk/security/fawsecurity"
	"fmt"
	"hash"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"regexp/syntax"
	"strings"
	"time"
	"unicode"
)

//go:embed security/customav_signatures.json
var avBuiltinDB []byte

const avSampleLimit = 16 << 20
const avFindingLimit = 2000
const avFileLimit = 10000
const avByteLimit = 20 << 30
const avNestedLimit = 1 << 30
const avDepthLimit = 3

type avFinding struct {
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

// avCoverage is additive report metadata: it separates the full SHA-256
// identity from the byte ranges actually covered by content rules. A file is
// "full" only when every applicable rule saw every byte.
type avCoverage struct {
	Status        string `json:"status"`        // "full" | "partial" | "none"
	Identity      string `json:"identity"`      // "sha256_full" | "none"
	ContentRules  string `json:"content_rules"` // "all_bytes" | "prefix" | "not_applicable" | "none"
	BytesTotal    uint64 `json:"bytes_total"`
	BytesAnalyzed uint64 `json:"bytes_analyzed"`
	SkippedType   string `json:"skipped_type,omitempty"`
}
type avResultCoverage struct {
	Status        string         `json:"status"`
	BytesTotal    uint64         `json:"bytes_total"`
	BytesAnalyzed uint64         `json:"bytes_analyzed"`
	FilesTotal    int            `json:"files_total"`
	FilesFull     int            `json:"files_full"`
	FilesPartial  int            `json:"files_partial"`
	FilesNone     int            `json:"files_none"`
	SkippedTypes  map[string]int `json:"skipped_types,omitempty"`
}
type avFile struct {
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
	Coverage        avCoverage      `json:"coverage"`
	Analysis        *avFileAnalysis `json:"analysis,omitempty"`
}
type avResult struct {
	Engine          string           `json:"engine"`
	LawoVersion     string           `json:"lawo_version,omitempty"`
	Version         string           `json:"version"`
	ReportVersion   int              `json:"report_version,omitempty"`
	EngineVersion   string           `json:"engine_version,omitempty"`
	RulesetVersion  string           `json:"ruleset_version,omitempty"`
	Verdict         string           `json:"verdict"`
	ArchiveSHA256   string           `json:"archive_sha256"`
	ArchiveSize     int64            `json:"archive_size"`
	ContainerFormat string           `json:"container_format"`
	FormatVersion   int              `json:"format_version,omitempty"`
	ScanScope       string           `json:"scan_scope"`
	ScanComplete    bool             `json:"scan_complete"`
	Score           int              `json:"score"`
	IntegrityOK     bool             `json:"outer_integrity_ok"`
	UserOverride    bool             `json:"user_override"`
	OverrideAt      string           `json:"override_at,omitempty"`
	ReportTruncated bool             `json:"report_truncated"`
	CheckedAt       string           `json:"checked_at"`
	Complete        bool             `json:"complete"`
	MalwareSignal   int              `json:"malware_signal_score"`
	TestSignal      int              `json:"test_signal_score"`
	ReviewSignal    int              `json:"review_signal_score"`
	Findings        []avFinding      `json:"findings"`
	Files           []avFile         `json:"files"`
	Coverage        avResultCoverage `json:"coverage"`
	Limitations     []string         `json:"limitations"`
	Stats           *avResultStats   `json:"stats,omitempty"`
}

// coverageIncomplete is true only for new-style coverage explicitly marked
// partial/none. Empty status means a legacy report without coverage metadata
// and keeps the historical complete/state behaviour. Runtime results always
// get coverage in finish().
func (r avResult) coverageIncomplete() bool {
	return r.Coverage.Status != "" && r.Coverage.Status != "full"
}
func (r avResult) blocked() bool   { return r.MalwareSignal > 0 || r.TestSignal > 0 }
func (r avResult) permitted() bool { return r.Complete && !r.blocked() && !r.coverageIncomplete() }
func (r avResult) state() string {
	// No false green: partial/none coverage can never render as clear, even
	// if a report was decoded or constructed with complete=true.
	incomplete := !r.Complete || r.coverageIncomplete()
	sdkStatus := fawsecurity.StatusFor(fawsecurity.ScanResult{Verdict: "NO POSITIVE MALWARE INDICATORS", MalwareSignal: r.MalwareSignal, TestSignal: r.TestSignal, ReviewSignal: r.ReviewSignal, Incomplete: incomplete})
	_ = sdkStatus
	if sdkStatus == "blocked" {
		return "blocked"
	}
	if r.TestSignal > 0 {
		return "test"
	}
	if sdkStatus == "incomplete" {
		return "incomplete"
	}
	if sdkStatus == "review" {
		return "review"
	}
	return "clear"
}
func (r avResult) label() string {
	if r.UserOverride {
		return tr("Риск разрешён пользователем · предупреждения CustomAV сохранены")
	}
	if !r.IntegrityOK {
		for _, f := range r.Findings {
			if strings.Contains(f.Rule, "INTEGRITY") || strings.Contains(f.Rule, "READ_ERROR") || strings.Contains(f.Rule, "CATALOGUE_ERROR") || strings.Contains(f.Rule, "ARCHIVE_CHANGED") {
				return tr("Архив повреждён или недоступен · операции заблокированы")
			}
		}
	}
	switch r.state() {
	case "blocked":
		return tr("Обнаружены подозрительные признаки · операции заблокированы")
	case "test":
		return tr("Обнаружена тестовая сигнатура · EICAR / проверка правил")
	case "incomplete":
		return tr("Проверка неполная · требуется решение пользователя")
	case "review":
		return tr("Требуется ручная проверка · есть предупреждения")
	default:
		return tr("Угрозы не обнаружены · статический анализ CustomAV")
	}
}
func (r avResult) summary() string {
	var b strings.Builder
	fmt.Fprintf(&b, tr("%s\n\nCustomAV Faw Edition · 1.7\nSHA-256 архива: %s\nРазмер архива: %d байт\nПроверено записей файлов: %d\n\n"), r.label(), r.ArchiveSHA256, r.ArchiveSize, len(r.Files))
	if line := avCoverageLine(r.Coverage); line != "" {
		b.WriteString(line)
		b.WriteString("\n\n")
	}
	for i, f := range r.Findings {
		if i >= 8 {
			b.WriteString(tr("Остальные записи — в полном JSON-отчёте.\n"))
			break
		}
		fmt.Fprintf(&b, "%s\n%s: %s\n\n", avShort(f.Path, 120), f.Rule, avShort(f.Detail, 180))
	}
	if len(r.Findings) == 0 {
		b.WriteString(tr("Положительных признаков по установленным правилам не найдено.\n\n"))
	}
	b.WriteString(tr("Это не гарантия отсутствия вирусов. Эвристики могут ошибаться. Внешние приложения не изолированы. Полный JSON-отчёт можно сохранить через меню «…»."))
	return b.String()
}

// avSkippedPriority keeps the most informative reason when more than one
// limitation hits the same file (or its ancestor row), for example a nested
// container limitation combined with a prefix-only fallback: the structural
// reason wins over the generic prefix reason.
var avSkippedPriority = map[string]int{
	"":                             0,
	"content_prefix_only":          1,
	"script_prefix":                2,
	"text_prefix":                  2,
	"pe_structure_prefix":          2,
	"nested_archive_over_limit":    3,
	"nested_container_unsupported": 3,
	"scan_cancelled":               4,
	"file_limit":                   4,
	"byte_limit":                   4,
	"nested_limit":                 4,
	"depth_limit":                  4,
	"parse_error":                  4,
}

var avSkippedOrder = []string{
	"content_prefix_only",
	"pe_structure_prefix",
	"nested_archive_over_limit",
	"nested_container_unsupported",
	"script_prefix",
	"text_prefix",
	"scan_cancelled",
	"file_limit",
	"byte_limit",
	"nested_limit",
	"depth_limit",
	"parse_error",
}

func avSkippedType(rule string) string {
	switch rule {
	case "FILE_ANALYSIS_LIMIT":
		return "content_prefix_only"
	case "PE_STRUCTURE_LIMIT":
		return "pe_structure_prefix"
	case "NESTED_ARCHIVE_LIMIT":
		return "nested_archive_over_limit"
	case "NESTED_CONTAINER_NOT_SCANNED":
		return "nested_container_unsupported"
	case "SCRIPT_ANALYSIS_LIMIT":
		return "script_prefix"
	case "TEXT_ANALYSIS_LIMIT":
		return "text_prefix"
	case "SCAN_CANCELLED":
		return "scan_cancelled"
	case "SCAN_FILE_LIMIT":
		return "file_limit"
	case "SCAN_BYTE_LIMIT":
		return "byte_limit"
	case "NESTED_SIZE_LIMIT":
		return "nested_limit"
	case "NESTED_DEPTH_LIMIT":
		return "depth_limit"
	case "PE_PARSE_LIMITED", "PE_IMPORTS_LIMITED", "JAVA_PARSE_LIMITED",
		"BAD_NESTED_ZIP", "NESTED_ZIP_UNSUPPORTED", "NESTED_READ_ERROR",
		"NESTED_CRC_OR_SIZE_ERROR", "NESTED_FAW_ERROR", "NESTED_TEMP_ERROR",
		"ARCHIVE_READ_ERROR", "ARCHIVE_SCAN_ERROR", "ARCHIVE_CATALOGUE_ERROR",
		"BUILTIN_SIGNATURE_ERROR", "SIGNATURE_DB_ERROR":
		return "parse_error"
	}
	return ""
}
func minU64(a, b uint64) uint64 {
	if a < b {
		return a
	}
	return b
}

// markCoverage records a limitation on one file row. It never upgrades a
// partial/none coverage to full and never erases a more informative reason.
// A limitation always makes the row partial unless it was already none.
func (f *avFile) markCoverage(skipped string) {
	if f.Coverage.Status == "" {
		f.Coverage = avCoverage{Status: "full", Identity: "sha256_full", ContentRules: "all_bytes", BytesTotal: f.Size, BytesAnalyzed: f.Size}
	}
	if f.Coverage.Status == "full" {
		f.Coverage.Status = "partial"
	}
	if f.Coverage.Identity == "" {
		f.Coverage.Identity = "sha256_full"
	}
	if f.Coverage.BytesTotal == 0 && f.Size > 0 {
		f.Coverage.BytesTotal = f.Size
	}
	if f.Coverage.BytesAnalyzed == 0 && f.Size > 0 && f.Coverage.ContentRules != "prefix" {
		f.Coverage.BytesAnalyzed = f.Size
	}
	switch skipped {
	case "content_prefix_only":
		if f.Coverage.ContentRules == "all_bytes" || f.Coverage.ContentRules == "" {
			f.Coverage.ContentRules = "prefix"
		}
		if f.Size > avSampleLimit {
			f.Coverage.BytesAnalyzed = minU64(f.Coverage.BytesAnalyzed, avSampleLimit)
		}
	case "script_prefix":
		if f.Coverage.ContentRules == "all_bytes" || f.Coverage.ContentRules == "" {
			f.Coverage.ContentRules = "prefix"
		}
		f.Coverage.BytesAnalyzed = minU64(f.Coverage.BytesAnalyzed, 2_000_000)
	case "text_prefix":
		if f.Coverage.ContentRules == "all_bytes" || f.Coverage.ContentRules == "" {
			f.Coverage.ContentRules = "prefix"
		}
		f.Coverage.BytesAnalyzed = minU64(f.Coverage.BytesAnalyzed, 10_000_000)
	}
	if avSkippedPriority[skipped] > avSkippedPriority[f.Coverage.SkippedType] {
		f.Coverage.SkippedType = skipped
	}
}

func avSkippedText(skipped string) string {
	switch skipped {
	case "content_prefix_only":
		return tr("правила применены только к первым 16 МиБ")
	case "pe_structure_prefix":
		return tr("структура PE разобрана только в первых 16 МиБ")
	case "nested_archive_over_limit":
		return tr("вложенный архив превышает безопасный лимит и не раскрыт")
	case "nested_container_unsupported":
		return tr("вложенный контейнер не раскрыт")
	case "script_prefix":
		return tr("правила скрипта применены только к первым 2 МБ")
	case "text_prefix":
		return tr("текстовые эвристики применены только к первым 10 МБ")
	case "scan_cancelled":
		return tr("проверка отменена")
	case "file_limit":
		return tr("достигнут лимит 10 000 файлов")
	case "byte_limit":
		return tr("достигнут суммарный лимит данных")
	case "nested_limit":
		return tr("достигнут лимит вложенных данных 1 ГиБ")
	case "depth_limit":
		return tr("достигнут лимит глубины вложенности")
	case "parse_error":
		return tr("ошибка разбора или чтения")
	}
	return ""
}

func avCoverageReason(c avResultCoverage) string {
	var parts []string
	for _, key := range avSkippedOrder {
		if c.SkippedTypes[key] > 0 {
			if text := avSkippedText(key); text != "" {
				parts = append(parts, text)
			}
		}
	}
	return strings.Join(parts, "; ")
}

func avCoverageLine(c avResultCoverage) string {
	switch c.Status {
	case "full":
		return fmt.Sprintf(tr("Покрытие: полное — проверено %d из %d байт"), c.BytesAnalyzed, c.BytesTotal)
	case "partial":
		if reason := avCoverageReason(c); reason != "" {
			return fmt.Sprintf(tr("Покрытие: частичное — проверено %d из %d байт; %s"), c.BytesAnalyzed, c.BytesTotal, reason)
		}
		return fmt.Sprintf(tr("Покрытие: частичное — проверено %d из %d байт"), c.BytesAnalyzed, c.BytesTotal)
	case "none":
		return fmt.Sprintf(tr("Покрытие: не установлено — проверено %d из %d байт"), c.BytesAnalyzed, c.BytesTotal)
	}
	return ""
}

func avCoverageShort(c avResultCoverage) string {
	switch c.Status {
	case "full":
		return tr("полное")
	case "partial":
		return tr("частичное")
	case "none":
		return tr("не установлено")
	default:
		return tr("неизвестно")
	}
}

type avSig struct {
	ID, Type, Classification, Description string
	Pattern                               []byte
	Regex                                 *regexp.Regexp
	// AnchorStart/AnchorEnd mark regexes whose every alternative begins with
	// ^/\A (beginning of text) or ends with $/\z (end of text), without
	// multiline mode. Such anchors must only be evaluated at the true file
	// start/EOF when a large file is scanned window by window.
	// LineAware marks regexes containing multiline ^/$ (OpBeginLine/OpEndLine):
	// their matches at synthetic window edges need one-byte non-line context
	// padding so a chunk boundary is not mistaken for a real line boundary.
	AnchorStart, AnchorEnd, LineAware bool
	// v2 sidecar metadata (optional; defaults keep v1 behavior).
	Severity   string
	Confidence string
	Tags       []string
	Scope      string // "", "top", "nested"
}
type avRun struct {
	ctx              context.Context
	source           []byte
	result           avResult
	signatures       []avSig
	consumed, nested uint64
	count            int
	seen             map[string]bool
	globalSkipped    map[string]bool
	progress         report
	rowPaths         map[string]bool   // rows already created (closing or closed)
	truncated        map[string]string // row path -> worst state of dropped findings

	// v2 stream matchers and report accumulators.
	matchersReady bool
	containsAC    *avAC
	slowContains  []int
	regexSigs     []int
	v2Started     time.Time
	v2Analyses    map[string]*avFileAnalysis
	v2Stages      int
}

func avFindingCandidate(category string, points int) string {
	switch category {
	case "malware":
		return "blocked"
	case "test":
		return "test"
	}
	if points > 0 {
		return "review"
	}
	return "incomplete"
}

// markTruncated remembers the worst finding that could not be stored because
// the 2000-finding report limit was reached. Without this, a file whose only
// finding was dropped (for example an EICAR test signature after 2000 other
// findings) would render as clear/complete while the report itself said
// blocked/truncated. Ancestor container rows are updated too because their
// state is derived from descendant finding paths.
func (a *avRun) markTruncated(p, candidate string) {
	if a.truncated == nil {
		a.truncated = map[string]string{}
	}
	mark := func(path string) {
		if path == "" || !a.rowPaths[path] {
			return
		}
		if avStatePriority[candidate] > avStatePriority[a.truncated[path]] {
			a.truncated[path] = candidate
		}
	}
	mark(p)
	for i := 0; i+2 <= len(p); i++ {
		if p[i] == '!' && p[i+1] == '/' {
			mark(p[:i])
		}
	}
}

type avContextKey struct{}

func avFromContext(ctx context.Context) *avRun { r, _ := ctx.Value(avContextKey{}).(*avRun); return r }
func newAVRun(ctx context.Context, db []byte, progress report) *avRun {
	a := &avRun{ctx: ctx, seen: map[string]bool{}, globalSkipped: map[string]bool{}, rowPaths: map[string]bool{}, progress: progress}
	a.result = avResult{Engine: "CustomAV", Version: "Faw Edition / native integration 1.7", ReportVersion: avReportVersion, EngineVersion: avEngineVersion, RulesetVersion: avRulesetVersion, Complete: true, ScanScope: "all_entries", CheckedAt: time.Now().UTC().Format(time.RFC3339), Findings: []avFinding{}, Files: []avFile{}, Limitations: []string{"Static rules only; targets are never executed. Unknown threats can evade detection; heuristic false positives are possible.", "Native adapted port, not the Python reference runtime. PE/JAR/PDF/script/name rules and signature layer are bounded.", "Text and script capability rules are contextual: bare keywords, comments, source string/definition tables and ordinary URLs do not score; strong command combinations (encoded/hidden interpreters, download-and-execute chains, persistence with remote execution) or a script download command with a URL do. This is bounded static heuristic analysis, not a commercial antivirus or sandbox.", "Byte rules stream over all bytes with bounded memory; nested ZIP/FAW and external RAR/7z/ISO/TAR/gzip/bzip2/xz/zstd containers are decoded natively up to depth 3, 1 GiB decoded total and a 1 GiB raw nested-container spool limit, and encrypted, unsupported, corrupt or over-limit nested containers mark the scan incomplete; PE structure is parsed from the first 16 MiB only.", "No cloud, sandbox, commercial reputation or signature update service. Default database contains EICAR only.", "Entropy/packer, staged-script and PE/ELF/PDF/Office heuristics are bounded static signals (first 16 MiB sample), not execution or a sandbox. Minecraft manifest/allowlist reputation from the reference is not ported."}}
	a.result.LawoVersion = customAVLawoVersion()
	if e := a.loadSignatures(avBuiltinDB); e != nil {
		a.incomplete("BUILTIN_SIGNATURE_ERROR", "[signature-db]", e.Error())
	}
	if e := a.loadSignatures(db); e != nil {
		a.incomplete("SIGNATURE_DB_ERROR", "[signature-db]", e.Error())
	}
	a.v2Started = time.Now()
	return a
}
func (a *avRun) add(severity, rule, p, detail, category string, points int) {
	a.addWithMeta(severity, rule, p, detail, category, points, avFindingMeta{})
}
func (a *avRun) addWithMeta(severity, rule, p, detail, category string, points int, meta avFindingMeta) {
	key := rule + "\x00" + p + "\x00" + detail
	if a.seen == nil {
		a.seen = map[string]bool{}
	}
	if a.seen[key] {
		return
	}
	// Keep blocking signal even when report storage is full.
	switch category {
	case "malware":
		a.result.MalwareSignal += points
	case "test":
		a.result.TestSignal += points
	case "review":
		a.result.ReviewSignal += points
	}
	if len(a.result.Findings) >= avFindingLimit {
		a.result.Complete = false
		a.result.ReportTruncated = true
		// Mark the key as seen even though its finding is not stored; without
		// this an identical finding reported again (for example an embedded PE
		// seen again in an overlapping window) would add its points twice.
		a.seen[key] = true
		a.markTruncated(p, avFindingCandidate(category, points))
		return
	}
	a.seen[key] = true
	f := avFinding{
		Severity: severity, Rule: rule, Path: p, Detail: detail, Category: category, Points: points,
		Confidence: meta.Confidence, Stage: meta.Stage, Tags: meta.Tags,
	}
	a.attachFindingEvidence(&f, a.source, meta)
	a.result.Findings = append(a.result.Findings, f)
}
func (a *avRun) incomplete(rule, p, detail string) {
	a.result.Complete = false
	skipped := avSkippedType(rule)
	matched := false
	for i := range a.result.Files {
		f := &a.result.Files[i]
		// Mark the named entry/descendants, archive-wide rows, and ancestor
		// containers: a ZIP whose member was not decoded is not fully covered.
		if p == "[archive]" || f.Path == p || strings.HasPrefix(f.Path, p+"!/") || strings.HasPrefix(p, f.Path+"!/") {
			matched = true
			f.Complete = false
			f.ScanComplete = false
			f.markCoverage(skipped)
			if f.State != "blocked" && f.State != "test" {
				f.State = "incomplete"
				f.Verdict = "incomplete_scan"
			}
		}
	}
	if skipped != "" && !matched {
		if a.globalSkipped == nil {
			a.globalSkipped = map[string]bool{}
		}
		a.globalSkipped[skipped] = true
	}
	a.add("medium", rule, p, detail, "review", 0)
}
func (a *avRun) loadSignatures(data []byte) error {
	if len(data) > 2<<20 {
		return errors.New(tr("Слишком большая база правил"))
	}
	var db struct {
		Version    int `json:"version"`
		Signatures []struct {
			ID, Type, Pattern, Classification, Description, Encoding string
			Severity, Confidence, Scope                              string
			Tags                                                     []string
		} `json:"signatures"`
	}
	if e := json.Unmarshal(data, &db); e != nil {
		return e
	}
	if (db.Version != 1 && db.Version != 2) || len(db.Signatures) == 0 || len(db.Signatures) > 256 {
		return errors.New(tr("Неподдерживаемая или пустая база правил"))
	}
	for _, r := range db.Signatures {
		if r.ID == "" || (r.Classification != "test" && r.Classification != "malware") {
			return errors.New(tr("Неверная классификация сигнатуры"))
		}
		sev := strings.TrimSpace(r.Severity)
		if len(sev) > 32 {
			sev = sev[:32]
		}
		conf := strings.TrimSpace(r.Confidence)
		if len(conf) > 32 {
			conf = conf[:32]
		}
		scope := strings.ToLower(strings.TrimSpace(r.Scope))
		switch scope {
		case "", "any":
			scope = ""
		case "top", "top_level":
			scope = "top"
		case "nested", "member":
			scope = "nested"
		default:
			return errors.New("invalid signature scope")
		}
		var tags []string
		for _, tag := range r.Tags {
			tag = strings.TrimSpace(tag)
			if tag == "" || len(tags) >= 16 {
				continue
			}
			if len(tag) > 64 {
				tag = tag[:64]
			}
			tags = append(tags, tag)
		}
		s := avSig{ID: r.ID, Type: r.Type, Classification: r.Classification, Description: r.Description, Severity: sev, Confidence: conf, Tags: tags, Scope: scope}
		var e error
		switch r.Type {
		case "exact", "contains":
			switch r.Encoding {
			case "":
				s.Pattern = []byte(r.Pattern)
			case "base64":
				s.Pattern, e = base64.StdEncoding.DecodeString(r.Pattern)
			case "hex":
				s.Pattern, e = hex.DecodeString(r.Pattern)
			default:
				e = errors.New(tr("Неизвестная кодировка сигнатуры"))
			}
			if e != nil {
				return e
			}
			if len(s.Pattern) == 0 || len(s.Pattern) > 1<<20 {
				return errors.New(tr("Неверная длина сигнатуры"))
			}
		case "regex":
			if len(r.Pattern) == 0 || len(r.Pattern) > 4096 {
				return errors.New(tr("Слишком сложное regex-правило"))
			}
			s.Regex, e = regexp.Compile("(?is)" + r.Pattern)
			if e != nil {
				return e
			}
			s.AnchorStart, s.AnchorEnd, s.LineAware = avRegexAnchorInfo("(?is)" + r.Pattern)
		default:
			return errors.New(tr("Неизвестный тип сигнатуры"))
		}
		duplicate := false
		for _, old := range a.signatures {
			if old.ID == s.ID {
				duplicate = true
				if old.Type != s.Type || old.Classification != s.Classification || !bytes.Equal(old.Pattern, s.Pattern) || (old.Regex != nil && s.Regex != nil && old.Regex.String() != s.Regex.String()) {
					return errors.New(tr("Повторяющийся идентификатор сигнатуры"))
				}
			}
		}
		if !duplicate {
			a.signatures = append(a.signatures, s)
		}
	}
	return nil
}

// avRegexAnchors reports whether every match of a compiled expression must
// begin at the very start of the text (^ or \A without multiline mode) and/or
// end at the very end of the text ($ or \z without multiline mode). The AST
// is used so escaped literals, character classes and inline flags are handled
// correctly. Multiline ^/$ (OpBeginLine/OpEndLine) are not text anchors; they
// are reported separately by LineAware/avRegexAnchorInfo.
func avRegexAnchors(expr string) (start, end bool) {
	start, end, _ = avRegexAnchorInfo(expr)
	return start, end
}

func avRegexAnchorInfo(expr string) (start, end, lineAware bool) {
	re, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return false, false, false
	}
	re = re.Simplify()
	return avRegexStartAnchored(re), avRegexEndAnchored(re), avRegexHasLineAnchors(re)
}

// avRegexHasLineAnchors reports whether the parsed expression contains a
// multiline ^ or $ anywhere (including inside alternations/groups).
func avRegexHasLineAnchors(re *syntax.Regexp) bool {
	if re == nil {
		return false
	}
	if re.Op == syntax.OpBeginLine || re.Op == syntax.OpEndLine {
		return true
	}
	for _, sub := range re.Sub {
		if avRegexHasLineAnchors(sub) {
			return true
		}
	}
	return false
}

func avRegexUnwrap(re *syntax.Regexp) *syntax.Regexp {
	for re != nil && re.Op == syntax.OpCapture && len(re.Sub) == 1 {
		re = re.Sub[0]
	}
	return re
}

func avRegexStartAnchored(re *syntax.Regexp) bool {
	re = avRegexUnwrap(re)
	if re == nil {
		return false
	}
	switch re.Op {
	case syntax.OpBeginText:
		return true
	case syntax.OpConcat:
		for _, sub := range re.Sub {
			if sub.Op == syntax.OpEmptyMatch {
				continue
			}
			return avRegexStartAnchored(sub)
		}
	case syntax.OpAlternate:
		if len(re.Sub) == 0 {
			return false
		}
		for _, sub := range re.Sub {
			if !avRegexStartAnchored(sub) {
				return false
			}
		}
		return true
	}
	return false
}

func avRegexEndAnchored(re *syntax.Regexp) bool {
	re = avRegexUnwrap(re)
	if re == nil {
		return false
	}
	switch re.Op {
	case syntax.OpEndText:
		return true
	case syntax.OpConcat:
		for i := len(re.Sub) - 1; i >= 0; i-- {
			sub := re.Sub[i]
			if sub.Op == syntax.OpEmptyMatch {
				continue
			}
			return avRegexEndAnchored(sub)
		}
	case syntax.OpAlternate:
		if len(re.Sub) == 0 {
			return false
		}
		for _, sub := range re.Sub {
			if !avRegexEndAnchored(sub) {
				return false
			}
		}
		return true
	}
	return false
}

func runtimeSignatureDB() ([]byte, error) {
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	p := filepath.Join(filepath.Dir(exe), "customav_signatures.json")
	st, e := os.Lstat(p)
	if os.IsNotExist(e) {
		return avBuiltinDB, nil
	}
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || isLink(st) || platformUnsafe(p, st) || st.Size() > 2<<20 {
		return nil, errors.New(tr("Недопустимый файл customav_signatures.json"))
	}
	return os.ReadFile(p)
}
func newRuntimeAV(ctx context.Context, progress report) *avRun {
	db, e := runtimeSignatureDB()
	if e != nil {
		a := newAVRun(ctx, avBuiltinDB, progress)
		a.incomplete("SIGNATURE_DB_ERROR", "[signature-db]", e.Error())
		return a
	}
	return newAVRun(ctx, db, progress)
}
func (a *avRun) aggregateCoverage() avResultCoverage {
	c := avResultCoverage{Status: "full", SkippedTypes: map[string]int{}}
	rank := map[string]int{"full": 0, "partial": 1, "none": 2}
	worst := 0
	for _, f := range a.result.Files {
		c.FilesTotal++
		status := f.Coverage.Status
		switch status {
		case "full":
			c.FilesFull++
		case "partial":
			c.FilesPartial++
		default:
			c.FilesNone++
			status = "none"
		}
		if rank[status] > worst {
			worst = rank[status]
		}
		c.BytesTotal += f.Coverage.BytesTotal
		if f.Coverage.BytesTotal == 0 && f.Size > 0 {
			c.BytesTotal += f.Size
		}
		c.BytesAnalyzed += f.Coverage.BytesAnalyzed
		if f.Coverage.SkippedType != "" {
			c.SkippedTypes[f.Coverage.SkippedType]++
		}
	}
	if len(a.result.Files) == 0 {
		if a.result.Complete {
			c.Status = "full"
		} else {
			c.Status = "none"
		}
	} else {
		switch worst {
		case 0:
			c.Status = "full"
		case 1:
			c.Status = "partial"
		default:
			c.Status = "none"
		}
	}
	if c.Status == "full" && !a.result.Complete {
		c.Status = "partial"
	}
	for skipped := range a.globalSkipped {
		if skipped != "" && c.SkippedTypes[skipped] == 0 {
			c.SkippedTypes[skipped]++
		}
	}
	if len(c.SkippedTypes) == 0 {
		c.SkippedTypes = nil
	}
	return c
}

func (a *avRun) finish() avResult {
	a.result.Coverage = a.aggregateCoverage()
	// No false green: incomplete coverage can never leave Complete set.
	if a.result.Coverage.Status != "full" {
		a.result.Complete = false
	}
	a.result.ScanComplete = a.result.Complete && a.result.ScanScope == "all_entries"
	a.result.Score = a.result.MalwareSignal + a.result.TestSignal + a.result.ReviewSignal
	a.result.Stats = a.computeV2Stats()
	switch a.result.state() {
	case "blocked":
		a.result.Verdict = "SUSPICIOUS / DO NOT RUN"
	case "test":
		a.result.Verdict = "TEST SIGNATURE DETECTED"
	case "incomplete":
		a.result.Verdict = "INCOMPLETE SCAN / MANUAL REVIEW"
	case "review":
		a.result.Verdict = "MODIFIED OR UNTRUSTED / MANUAL REVIEW"
	default:
		a.result.Verdict = "NO POSITIVE MALWARE INDICATORS"
	}
	return a.result
}
func (a *avRun) requirePermit() error {
	r := a.finish()
	if consentPermits(a.ctx, r) {
		a.result.UserOverride = true
		c := a.ctx.Value(avConsentKey{}).(avConsent)
		a.result.OverrideAt = c.At
		return nil
	}
	if !r.permitted() {
		return fmt.Errorf("CustomAV: %s", r.label())
	}
	return nil
}

type avWriter struct {
	run             *avRun
	name            string
	depth           int
	sum             hash.Hash
	size            uint64
	sample          []byte
	stream          *avStream
	pending         []byte
	closed          bool
	containerFormat string
	failedReason    string

	// Bounded private-Temp spool for nested containers larger than the 16 MiB
	// sample (see customav_nested.go). spoolFormat/spoolKind/etc are retained
	// even after an over-limit/error cleanup so Close can report the reason.
	spool         *avNestedSpool
	spoolTried    bool
	spoolOver     bool
	spoolErr      error
	spoolFormat   string
	spoolKind     int
	spoolExternal bool
	spoolZIP      bool
	spoolFAW      bool
}

func (a *avRun) file(name string, depth int) (io.WriteCloser, error) {
	a.count++
	if a.count > avFileLimit {
		a.incomplete("SCAN_FILE_LIMIT", name, tr("Лимит проверки — 10 000 файлов, включая вложенные"))
		return nil, errors.New(tr("Превышен лимит файлов CustomAV"))
	}
	return &avWriter{run: a, name: name, depth: depth, sum: sha256.New(), containerFormat: a.result.ContainerFormat}, nil
}
func (w *avWriter) Write(p []byte) (int, error) {
	if e := check(w.run.ctx); e != nil {
		w.failedReason = "scan_cancelled"
		return 0, e
	}
	if uint64(len(p)) > avByteLimit-w.run.consumed {
		w.failedReason = "byte_limit"
		w.run.incomplete("SCAN_BYTE_LIMIT", w.name, tr("Превышен суммарный лимит проверки"))
		return 0, errors.New(tr("Превышен лимит данных CustomAV"))
	}
	if w.depth > 0 && uint64(len(p)) > avNestedLimit-w.run.nested {
		w.failedReason = "nested_limit"
		w.run.incomplete("NESTED_SIZE_LIMIT", w.name, tr("Вложенные контейнеры ограничены 1 ГиБ"))
		return 0, errors.New(tr("Превышен лимит вложенных данных"))
	}
	w.run.consumed += uint64(len(p))
	if w.depth > 0 {
		w.run.nested += uint64(len(p))
	}
	w.size += uint64(len(p))
	w.sum.Write(p)
	sampleAdded := w.appendSampleV2(p)
	// Streaming analysis starts only once the file exceeds the 16 MiB sample.
	// Smaller files are analyzed once in a single final window at Close, so
	// they no longer pay for streaming windows, overlap re-scans and a second
	// full-file regex pass.
	if w.size > avStreamThreshold {
		if w.stream == nil {
			w.run.ensureStreamMatchers()
			w.stream = newAVStream(w.run, w.name, avMagic(w.sample), strings.ToLower(path.Ext(w.name)))
			w.stream.feed(w.sample)
			if sampleAdded < len(p) {
				w.stream.feed(p[sampleAdded:])
			}
		} else {
			w.stream.feed(p)
		}
	}
	w.spoolWrite(p, sampleAdded)
	return len(p), nil
}
func (w *avWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	// The inert spool file stays open until analyze() finishes reading it.
	defer w.cleanupSpool()
	if w.stream == nil {
		w.stream = newAVStream(w.run, w.name, avMagic(w.sample), strings.ToLower(path.Ext(w.name)))
	}
	if w.size <= avStreamThreshold {
		w.stream.scanAll(w.sample)
	} else {
		if len(w.pending) > 0 {
			w.stream.feed(w.pending)
			w.pending = nil
		}
		w.stream.finish()
	}
	full := w.size <= avSampleLimit
	kind := w.stream.kind
	idx := len(w.run.result.Files)
	f := avFile{Path: w.name, Size: w.size, SHA256: hex.EncodeToString(w.sum.Sum(nil)), Format: kind, Complete: true}
	switch {
	case w.size == 0:
		f.Coverage = avCoverage{Status: "full", Identity: "sha256_full", ContentRules: "not_applicable"}
	default:
		// Byte rules were applied to every byte by the streaming scanner.
		// Structural limits (PE/ZIP/FAW/unsupported containers) mark the row
		// partial below before it can be considered complete.
		f.Coverage = avCoverage{Status: "full", Identity: "sha256_full", ContentRules: "all_bytes", BytesTotal: w.size, BytesAnalyzed: w.size}
	}
	w.run.result.Files = append(w.run.result.Files, f)
	w.run.rowPaths[w.name] = true
	if w.failedReason != "" {
		w.run.result.Files[idx].Complete = false
		w.run.result.Files[idx].markCoverage(w.failedReason)
	}
	w.run.analyze(w.name, w.sample, full, w.depth, w.stream, w.nestedInfo(full))
	state := "clear"
	if s := w.run.truncated[w.name]; avStatePriority[s] > avStatePriority[state] {
		state = s
	}
	for _, f := range w.run.result.Findings {
		if f.Path == w.name || strings.HasPrefix(f.Path, w.name+"!/") {
			if candidate := avFindingCandidate(f.Category, f.Points); avStatePriority[candidate] > avStatePriority[state] {
				state = candidate
			}
		}
	}
	row := &w.run.result.Files[idx]
	row.Analysis = w.run.takeAnalysis(w.name)
	if state == "clear" && row.Coverage.Status != "full" {
		state = "incomplete"
	}
	row.State = state
	row.Entry = w.name
	row.ContainerFormat = w.containerFormat
	row.ScanComplete = row.Coverage.Status == "full" && state != "incomplete"
	row.Verdict = map[string]string{"clear": "no_positive_indicators", "blocked": "suspicious", "test": "test_signature_detected", "review": "manual_review", "incomplete": "incomplete_scan"}[state]
	if state == "incomplete" || row.Coverage.Status != "full" {
		row.Complete = false
	}
	w.releaseSampleV2()
	w.stream.release()
	w.stream = nil
	return nil
}
func avMagic(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("MZ")):
		return "pe"
	case bytes.HasPrefix(b, []byte("PK\x03\x04")) || bytes.HasPrefix(b, []byte("PK\x05\x06")) || bytes.HasPrefix(b, []byte("PK\x07\x08")):
		return "zip"
	case bytes.HasPrefix(b, fawMagic[:]):
		return "faw"
	case bytes.HasPrefix(b, []byte("Rar!\x1a\x07")):
		return "rar"
	case bytes.HasPrefix(b, []byte("7z\xbc\xaf\x27\x1c")):
		return "7z"
	case bytes.HasPrefix(b, []byte("\x7fELF")):
		return "elf"
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return "pdf"
	case bytes.HasPrefix(b, []byte("OggS")):
		return "ogg"
	case bytes.HasPrefix(b, []byte("\x1f\x8b")):
		return "gzip"
	case bytes.HasPrefix(b, []byte("BZh")):
		return "bzip2"
	case bytes.HasPrefix(b, []byte("\xfd7zXZ")):
		return "xz"
	case bytes.HasPrefix(b, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		return "zstd"
	}
	if !bytes.Contains(b[:min(512, len(b))], []byte{0}) {
		return "text"
	}
	return "data"
}

var avHighBytes = []string{"cmd.exe", "powershell", "wscript", "cscript", "mshta", "certutil", "bitsadmin", "encodedcommand", "frombase64string", "xmrig", "monero", "bitcoin", "discord.com/api/webhooks", "createremotethread", "writeprocessmemory", "urldownloadtofile", "winhttpopen", "internetopena"}
var avScripts = map[string]bool{".bat": true, ".cmd": true, ".ps1": true, ".vbs": true, ".vbe": true, ".js": true, ".jse": true, ".wsf": true, ".hta": true, ".sh": true}
var avPE = map[string]bool{".exe": true, ".dll": true, ".scr": true, ".sys": true, ".ocx": true, ".cpl": true}
var avArchiveExt = map[string]bool{".faw": true, ".zip": true, ".jar": true, ".apk": true, ".xpi": true, ".docx": true, ".xlsx": true, ".pptx": true, ".docm": true, ".xlsm": true, ".pptm": true, ".rar": true, ".7z": true, ".tar": true, ".gz": true, ".bz2": true, ".xz": true, ".tgz": true}

// avFAWVolumeName reports FAW 4 split-volume names such as archive.faw.001
// (base .faw plus a numeric 3+ digit volume suffix; matches faw4VolumeSuffix).
func avFAWVolumeName(name string) bool {
	base := strings.ToLower(path.Base(strings.ReplaceAll(name, "\\", "/")))
	i := strings.LastIndex(base, ".faw.")
	if i < 0 {
		return false
	}
	rest := base[i+5:]
	if len(rest) < 3 {
		return false
	}
	for j := 0; j < len(rest); j++ {
		if rest[j] < '0' || rest[j] > '9' {
			return false
		}
	}
	return true
}

var avDisguise = regexp.MustCompile(`(?i)\.(txt|pdf|jpg|png|doc|mp3)\.(exe|scr|bat|cmd|js|vbs|dll)$`)
var avLongB64 = regexp.MustCompile(`[A-Za-z0-9+/]{160,}={0,2}`)

// avURL captures the real host. Optional userinfo (user:pass@) is skipped so
// that http://example.com@203.0.113.9/x reports 203.0.113.9, not example.com.
var avURL = regexp.MustCompile(`(?i)https?://(?:[^/\s@"'<>()]+@)?(\[[0-9a-f:.]+\]|[a-z0-9.-]+)`)

func avHits(b []byte, terms []string) []string {
	var hits []string
	low := bytes.ToLower(b)
	for _, s := range terms {
		if bytes.Contains(low, []byte(s)) {
			hits = append(hits, s)
		}
	}
	return hits
}
func (a *avRun) nameSignals(name string) {
	base := path.Base(name)
	ext := strings.ToLower(path.Ext(name))
	invisible, bidi := false, false
	for _, c := range name {
		invisible = invisible || unicode.IsControl(c) || unicode.Is(unicode.Cf, c) || c == 0x115f || c == 0x1160
		bidi = bidi || c == 0x202e || c == 0x2066 || c == 0x2067 || c == 0x2068
	}
	// NONASCII_EXECUTABLE_NAME is about the executable/script file name, not
	// its parent directories: папка/build.sh has an ASCII script name.
	nonascii := false
	for _, c := range base {
		if c > 127 {
			nonascii = true
			break
		}
	}
	if invisible {
		a.add("medium", "UNICODE_HIDDEN_NAME", name, tr("Невидимые управляющие символы в имени"), "review", 4)
	}
	if nonascii && (avPE[ext] || avScripts[ext]) {
		a.add("medium", "NONASCII_EXECUTABLE_NAME", name, tr("Не-ASCII имя приложения/скрипта"), "review", 8)
	}
	if avDisguise.MatchString(base) {
		a.add("high", "DOUBLE_EXTENSION", name, tr("Исполняемый файл замаскирован двойным расширением"), "malware", 55)
	}
	if bidi {
		a.add("high", "BIDI_FILENAME", name, tr("Направление текста маскирует имя"), "malware", 55)
	}
}
func (a *avRun) analyze(name string, b []byte, full bool, depth int, s *avStream, nest *avNestedInfo) {
	prevSource := a.source
	a.source = b
	defer func() { a.source = prevSource }()
	if e := check(a.ctx); e != nil {
		a.incomplete("SCAN_CANCELLED", name, e.Error())
		return
	}
	ext := strings.ToLower(path.Ext(name))
	if ext == ".class" {
		if constants, ok := avJavaStrings(b); ok {
			if hits := avHits(constants, avHighBytes); len(hits) > 0 {
				a.add("high", "JAVA_HIGH_RISK_CONSTANT", name, strings.Join(hits, ", "), "malware", 45)
			}
		} else {
			a.incomplete("JAVA_PARSE_LIMITED", name, tr("Некорректный constant pool"))
		}
		if !full {
			a.incomplete("FILE_ANALYSIS_LIMIT", name, tr("SHA-256 рассчитан полностью; правила применены только к первым 16 МиБ"))
		}
	}
	a.nameSignals(name)
	kind := avMagic(b)
	if s != nil && s.kind != "" {
		kind = s.kind
	}
	var normal []byte
	normalReady := false
	for i := range a.signatures {
		sig := &a.signatures[i]
		hit := false
		switch sig.Type {
		case "exact":
			if full {
				if bytes.Equal(b, sig.Pattern) {
					hit = true
				} else if !bytes.ContainsAny(sig.Pattern, "\r\n") {
					// Normalized comparison is equivalent to TrimSpace(b)==pattern
					// when the pattern itself has no CR/LF; avoids copying the
					// whole sample twice for the common EICAR-style rule.
					hit = bytes.Equal(bytes.TrimSpace(b), sig.Pattern)
				} else {
					if !normalReady {
						normal = bytes.TrimSpace(bytes.ReplaceAll(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n")))
						normalReady = true
					}
					hit = bytes.Equal(normal, sig.Pattern)
				}
			}
		case "contains":
			if full {
				hit = bytes.Contains(b, sig.Pattern)
			} else {
				hit = s != nil && i < len(s.sigHits) && s.sigHits[i]
			}
		case "regex":
			// Within the 16 MiB sample the whole file is available, so keep
			// exact single-buffer regex semantics (including ^/$ anchors and
			// matches longer than the stream overlap). Larger files use the
			// streaming window matches.
			if full {
				hit = sig.Regex.Match(b)
			} else {
				hit = s != nil && i < len(s.sigHits) && s.sigHits[i]
			}
		}
		if hit {
			if (sig.Scope == "top" && depth > 0) || (sig.Scope == "nested" && depth == 0) {
				continue
			}
			rule := "KNOWN_SIGNATURE"
			if sig.Classification == "test" {
				rule = "KNOWN_TEST_SIGNATURE"
			}
			sev := "high"
			if sig.Severity != "" {
				sev = sig.Severity
			}
			a.addWithMeta(sev, rule, name, sig.ID+": "+sig.Description, sig.Classification, 100, avFindingMeta{Confidence: sig.Confidence, Tags: sig.Tags})
		}
	}
	expected := map[string]map[string]bool{"pe": avPE, "zip": avArchiveExt, "faw": avArchiveExt, "rar": avArchiveExt, "7z": avArchiveExt, "pdf": {".pdf": true}, "ogg": {".ogg": true}, "gzip": avArchiveExt}
	if ex, ok := expected[kind]; ok && ext != "" && !ex[ext] && !(kind == "faw" && avFAWVolumeName(name)) {
		a.add("medium", "FORMAT_EXTENSION_MISMATCH", name, tr("Расширение ")+ext+tr(", обнаружен формат ")+kind, "review", 18)
	}
	// Script capability is contextual: a script is malware-blocked only for a
	// command-shaped combination (encoded/hidden PowerShell, download-and-run,
	// persistence with remote execution, a download command with a URL, ...).
	// A script file is not suspicious merely because of its extension, and a
	// bare keyword or URL in code/comments is not a capability signal. A long
	// base64 literal without an execution combination is review-only.
	if avScripts[ext] && s != nil {
		detail := strings.Join(s.evHits, ", ")
		if s.evStrong && detail != "" {
			if s.scrB64 {
				detail += ", long_base64"
			}
			a.add("high", "SCRIPT_CAPABILITY", name, detail, "malware", 45)
		} else if s.scrB64 {
			a.add("medium", "SCRIPT_CAPABILITY", name, "long_base64", "review", 15)
		}
	}
	switch kind {
	case "pe":
		if full {
			a.scanPE(name, b)
		} else {
			// The prefix parser is best-effort for large PE files: the file is
			// already marked partial as pe_structure_prefix and must not gain a
			// spurious parse_error from truncating the section table.
			a.scanPEWith(name, b, true)
			a.incomplete("PE_STRUCTURE_LIMIT", name, tr("структура PE разобрана только в первых 16 МиБ"))
		}
		if s != nil {
			if h := s.hitList(avHighBytes, s.highHit); len(h) > 0 {
				a.add("high", "PE_HIGH_RISK_STRING", name, strings.Join(h, ", "), "malware", 40)
			}
		}
	case "pdf":
		if s != nil {
			if h := s.hitList(avPDFTerms, s.pdfActiveHit); len(h) > 0 {
				a.add("medium", "PDF_ACTIVE_CONTENT", name, strings.Join(h, ", "), "review", 15)
			}
			if h := s.hitList(avHighBytes, s.highHit); len(h) > 0 {
				a.add("high", "PDF_HIGH_RISK_STRING", name, strings.Join(h, ", "), "malware", 45)
			}
			a.urlSignalHosts(name, s.urlHosts, "PDF_EXTERNAL_URL")
		}
	case "elf":
		if s != nil {
			if h := s.hitList(avELFterms, s.elfHit); len(h) > 0 {
				a.add("medium", "ELF_SHELL_OR_PERSISTENCE", name, strings.Join(h, ", "), "review", 20)
			}
		}
	case "text":
		// Contextual high-risk text: only a strong command combination (not a
		// bare keyword, comment, definition table or quoted example) scores as
		// malware. Scripts get their capability verdict above and share URL
		// handling here.
		if s != nil {
			if !avScripts[ext] && s.evStrong {
				a.add("high", "HIGH_RISK_TEXT", name, strings.Join(s.evHits, ", "), "malware", 45)
			}
			a.urlSignalHosts(name, s.urlHosts, "UNEXPECTED_URL")
		}
	}
	if an := a.runV2Analyzers(name, b, full, ext, kind, s, depth); an != nil {
		a.setAnalysis(name, an)
	}
	// Native nested-container scanning: ZIP/FAW via the existing decoders
	// (sample or bounded Temp spool above 16 MiB) and RAR/7z/ISO/TAR/compressed
	// streams through walkNestedArchive. Structural failures mark this row and
	// its container ancestors partial/incomplete with the precise reason.
	if nest != nil {
		switch {
		case nest.external:
			a.scanNestedExternal(name, b, full, depth, nest)
		case nest.zip:
			a.scanNestedBuiltinZIP(name, b, full, depth, nest)
		case nest.faw:
			a.scanNestedBuiltinFAW(name, b, full, depth, nest)
		}
	}
	// A bounded sample is still checked directly, as before streaming was
	// added. The stream additionally reports embedded PEs found in other
	// windows of large files; identical offsets deduplicate in a.add.
	if kind != "pe" && kind != "zip" && kind != "text" {
		start := min(1, len(b))
		if pos := bytes.Index(b[start:], []byte("MZ")); pos >= 0 {
			pos += start
			if pos+64 <= len(b) {
				off := int(uint64(b[pos+60]) | uint64(b[pos+61])<<8 | uint64(b[pos+62])<<16 | uint64(b[pos+63])<<24)
				if off > 0 && off < avEmbeddedPEOffsetLimit && pos+off+4 <= len(b) && bytes.Equal(b[pos+off:pos+off+4], []byte("PE\x00\x00")) {
					a.add("medium", "EMBEDDED_PE_SIGNATURE", name, fmt.Sprintf(tr("Смещение %d"), pos), "review", 25)
				}
			}
		}
	}
}

// urlSignalHosts reports only structurally suspicious hosts (IP literal,
// numeric host, punycode, .onion/.i2p, generic shortener). Ordinary
// documentation and infrastructure links (github.com, example.org,
// apache.org, json-schema.org, ...) are not review signals by themselves;
// URLs still participate in the contextual command combinations above.
func (a *avRun) urlSignalHosts(name string, hosts []string, rule string) {
	for _, host := range hosts {
		if avURLSuspicious(host) {
			a.add("medium", rule, name, host, "review", 12)
		}
	}
}
func hashArchive(ctx context.Context, p string) (string, int64, error) {
	paths := faw4InputFiles(p)
	h := sha256.New()
	var total int64
	buf := make([]byte, 1<<20)
	for _, path := range paths {
		lst, e := os.Lstat(path)
		if e != nil {
			return "", 0, e
		}
		if !lst.Mode().IsRegular() || isLink(lst) || platformUnsafe(path, lst) {
			return "", 0, errors.New(tr("Неподдерживаемый файл архива"))
		}
		f, e := os.Open(path)
		if e != nil {
			return "", 0, e
		}
		st, e := f.Stat()
		if e != nil {
			f.Close()
			return "", 0, e
		}
		if !st.Mode().IsRegular() || !os.SameFile(lst, st) || st.Size() != lst.Size() || st.Size() > int64(maxTotal)+(1<<30) || total > int64(maxTotal)+(1<<30)-st.Size() {
			f.Close()
			return "", 0, errors.New(tr("Неподдерживаемый файл архива"))
		}
		written := int64(0)
		remaining := st.Size()
		var ce error
		for remaining > 0 {
			if ce = check(ctx); ce != nil {
				break
			}
			want := len(buf)
			if int64(want) > remaining {
				want = int(remaining)
			}
			n, re := f.Read(buf[:want])
			if n > 0 {
				h.Write(buf[:n])
				written += int64(n)
				remaining -= int64(n)
			}
			if re != nil {
				if re == io.EOF {
					break
				}
				ce = re
				break
			}
		}
		if ce == nil && remaining != 0 {
			ce = errors.New(tr("Архив изменён или недоступен во время проверки"))
		}
		after, ae := f.Stat()
		f.Close()
		if ce != nil {
			return "", 0, ce
		}
		if ae != nil {
			return "", 0, ae
		}
		if written != st.Size() || after.Size() != st.Size() || !after.ModTime().Equal(st.ModTime()) || !os.SameFile(st, after) {
			return "", 0, errors.New(tr("Архив изменён или недоступен во время проверки"))
		}
		total += written
	}
	return hex.EncodeToString(h.Sum(nil)), total, nil
}
func scanSecurity(ctx context.Context, p string, progress report) avResult {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	a := newRuntimeAV(ctx, progress)
	hash, n, e := hashArchive(ctx, p)
	a.result.ArchiveSHA256 = hash
	a.result.ArchiveSize = n
	if e != nil {
		a.incomplete("ARCHIVE_READ_ERROR", "[archive]", e.Error())
		return a.finish()
	}
	version, _ := archiveVersion(p)
	if version > 0 || strings.EqualFold(filepath.Ext(p), ".faw") {
		a.result.ContainerFormat = "faw"
		a.result.FormatVersion = version
	} else {
		a.result.ContainerFormat = archiveFormatName(p)
	}
	if selectedName(ctx) != "" {
		a.result.ScanScope = "selected_entry"
		a.incomplete("PARTIAL_ARCHIVE_SCAN", "[archive]", tr("Проверка только одного entry не подтверждает весь архив"))
	}
	if version > 0 {
		ctx = context.WithValue(ctx, avMetadataVisitorKey{}, entryVisitor(func(entry archiveEntry) { a.nameSignals(entry.Name) }))
		var reader *FawReader
		reader, e = NewFawReader(p)
		if e == nil {
			e = reader.ReadAll(ctx, func(entry archiveEntry) (io.WriteCloser, error) { return a.file(entry.Name, 0) }, progress)
		}
	} else {
		ctx = context.WithValue(ctx, avContextKey{}, a)
		e = unpack(ctx, p, "", progress)
	}
	a.result.IntegrityOK = e == nil
	if e != nil {
		a.incomplete("ARCHIVE_SCAN_ERROR", "[archive]", e.Error())
	}
	after, size, e := hashArchive(ctx, p)
	if e != nil || hash != after || size != n {
		a.result.IntegrityOK = false
		a.incomplete("ARCHIVE_CHANGED", "[archive]", tr("Архив изменён или недоступен во время проверки"))
	}
	return a.finish()
}

// Called by all packers after closing .part but before publication.
// Called by extraction sinks after all content checks but before publication.
type avPublishGateKey struct{}
type avPublishGate func(string) error

func beforeArchivePublish(ctx context.Context, p string) error {
	if gate, ok := ctx.Value(avPublishGateKey{}).(avPublishGate); ok {
		return gate(p)
	}
	return check(ctx)
}
func securePack(ctx context.Context, inputs []string, out, format string, level int, progress report) (avResult, error) {
	var r avResult
	gate := avPublishGate(func(p string) error {
		emitWorkProgress(ctx, "scan", 0, 0)
		r = scanSecurity(context.WithValue(ctx, workReadPhaseKey{}, "scan"), p, progress)
		if !r.permitted() {
			return fmt.Errorf(tr("CustomAV: создание архива остановлено. %s\nПовторите упаковку и включите «Пропустить проверку CustomAV при создании», чтобы продолжить на свой риск."), r.Verdict)
		}
		return nil
	})
	e := pack(context.WithValue(ctx, avPublishGateKey{}, gate), inputs, out, format, level, progress)
	return r, e
}
func secureUnpack(ctx context.Context, p, dest string, progress report) (avResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	a := newRuntimeAV(ctx, progress)
	v, _ := archiveVersion(p)
	if v > 0 {
		a.result.ContainerFormat = "faw"
		a.result.FormatVersion = v
	} else {
		a.result.ContainerFormat = archiveFormatName(p)
	}
	h, n, e := hashArchive(ctx, p)
	a.result.ArchiveSHA256 = h
	a.result.ArchiveSize = n
	if e != nil {
		a.incomplete("ARCHIVE_READ_ERROR", "[archive]", e.Error())
		return a.finish(), e
	}
	ctx = context.WithValue(ctx, avContextKey{}, a)
	gate := avPublishGate(func(_ string) error {
		after, size, e := hashArchive(ctx, p)
		if e != nil || h != after || n != size {
			a.result.IntegrityOK = false
			a.incomplete("ARCHIVE_CHANGED", "[archive]", tr("Источник изменился во время распаковки"))
		}
		return a.requirePermit()
	})
	e = unpack(context.WithValue(ctx, avPublishGateKey{}, gate), p, dest, progress)
	if e != nil {
		a.incomplete("EXTRACTION_NOT_PUBLISHED", "[archive]", e.Error())
	}
	return a.finish(), e
}

// Hash and scan before target publication; Close does not itself run any file.
type avTeeWriter struct{ target, scan io.WriteCloser }

func (w *avTeeWriter) Write(p []byte) (int, error) {
	if _, e := w.scan.Write(p); e != nil {
		return 0, e
	}
	return w.target.Write(p)
}
func (w *avTeeWriter) Close() error {
	a := w.scan.Close()
	b := w.target.Close()
	if a != nil {
		return a
	}
	return b
}

func avShort(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func securePreview(ctx context.Context, archive, name, root string, approved avResult, progress report) (string, error) {
	return securePreviewMode(ctx, archive, name, root, approved, progress, false)
}

func securePreviewRaw(ctx context.Context, archive, name, root string, approved avResult, progress report) (string, error) {
	return securePreviewMode(ctx, archive, name, root, approved, progress, true)
}

func securePreviewMode(ctx context.Context, archive, name, root string, approved avResult, progress report, raw bool) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if approved.ScanScope != "all_entries" || (!approved.permitted() && !consentPermits(ctx, approved)) {
		return "", fmt.Errorf("CustomAV: %s", approved.label())
	}
	h, n, e := hashArchive(ctx, archive)
	if e != nil {
		return "", e
	}
	if h != approved.ArchiveSHA256 || n != approved.ArchiveSize {
		return "", fmt.Errorf("%s", tr("Архив изменился после проверки — откройте его заново"))
	}
	a := newRuntimeAV(ctx, progress)
	a.result.ScanScope = "selected_entry"
	a.result.ArchiveSHA256 = h
	a.result.ArchiveSize = n
	a.result.ContainerFormat = approved.ContainerFormat
	ctx = context.WithValue(ctx, avContextKey{}, a)
	gate := avPublishGate(func(_ string) error {
		after, size, e := hashArchive(ctx, archive)
		if e != nil || h != after || n != size {
			a.result.IntegrityOK = false
			a.incomplete("ARCHIVE_CHANGED", "[archive]", tr("Источник изменился во время просмотра"))
		}
		return a.requirePermit()
	})
	ctx = context.WithValue(ctx, avPublishGateKey{}, gate)
	if raw {
		return extractSelectedRaw(ctx, archive, name, root, progress)
	}
	return extractSelected(ctx, archive, name, root, progress)
}

func (a *avRun) fileInContainer(name string, depth int, container string) (io.WriteCloser, error) {
	w, e := a.file(name, depth)
	if e == nil {
		w.(*avWriter).containerFormat = container
	}
	return w, e
}
