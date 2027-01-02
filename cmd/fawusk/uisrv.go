package main

// Local web UI server shared by the Linux build and tests. The archiver core
// (FAW/ZIP/RAR/7z/ISO/TAR readers, extraction sink, CustomAV) is the same
// cross-platform Go code as on Windows; this file only exposes it to a
// browser bound to 127.0.0.1 with a random per-launch token.
import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"engine/v2/faw5"
)

//go:embed linuxui/index.html linuxui/app.js linuxui/style.css
var uiFiles embed.FS

const uiMaxBody = 1 << 20

type uiServer struct {
	token   string
	onQuit  func()
	heavy   chan struct{}
	mu      sync.Mutex
	srv     *http.Server
	baseCtx context.Context
	cancel  context.CancelFunc
	upd     uiUpdateJob
}

func newUIServer() *uiServer {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		// crypto/rand failure is fatal for token security; refuse to start.
		panic("fawusk: cannot generate UI token: " + e.Error())
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &uiServer{token: hex.EncodeToString(b[:]), heavy: make(chan struct{}, 1), baseCtx: ctx, cancel: cancel}
}

type uiEntry struct {
	Name      string `json:"name"`
	Path      string `json:"path,omitempty"`
	Dir       bool   `json:"dir"`
	Size      uint64 `json:"size"`
	SizeKnown bool   `json:"size_known"`
	Modified  int64  `json:"modified"`
	DateKnown bool   `json:"date_known"`
	Kind      string `json:"kind"`
}

type uiListing struct {
	Path    string    `json:"path"`
	Parent  string    `json:"parent"`
	Entries []uiEntry `json:"entries"`
}

func uiFSListing(p string) (uiListing, error) {
	var out uiListing
	if p == "" {
		home, e := os.UserHomeDir()
		if e != nil {
			return out, e
		}
		p = home
	}
	abs, e := filepath.Abs(p)
	if e != nil {
		return out, e
	}
	st, e := os.Stat(abs)
	if e != nil {
		return out, e
	}
	if !st.IsDir() {
		return out, errors.New(tr("Это не папка"))
	}
	list, e := os.ReadDir(abs)
	if e != nil {
		return out, e
	}
	if len(list) > maxFiles {
		return out, fmt.Errorf(tr("Лимит отображения — %d элементов"), maxFiles)
	}
	out.Path = abs
	if parent := filepath.Dir(abs); parent != abs {
		out.Parent = parent
	}
	out.Entries = make([]uiEntry, 0, len(list))
	for _, d := range list {
		info, ie := d.Info()
		if ie != nil {
			continue
		}
		full := filepath.Join(abs, d.Name())
		if info.Mode()&os.ModeSymlink != 0 {
			if target, se := os.Stat(full); se == nil {
				info = target
			}
		}
		en := uiEntry{Name: d.Name(), Path: full, Dir: info.IsDir(), Kind: "file"}
		if info.IsDir() {
			en.Kind = "folder"
		} else {
			en.Kind = iconKind(archiveEntry{Name: d.Name()})
			if info.Mode().IsRegular() && info.Size() >= 0 {
				en.Size = uint64(info.Size())
				en.SizeKnown = true
			}
		}
		if !info.ModTime().IsZero() {
			en.Modified = info.ModTime().Unix()
			en.DateKnown = true
		}
		out.Entries = append(out.Entries, en)
	}
	sort.SliceStable(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out, nil
}

func uiArchiveEntries(entries []archiveEntry) []uiEntry {
	out := make([]uiEntry, 0, len(entries))
	for _, a := range entries {
		en := uiEntry{Name: a.Name, Dir: a.Directory, Size: a.Size, SizeKnown: a.SizeKnown, Modified: a.Modified, DateKnown: a.DateKnown, Kind: iconKind(a)}
		out = append(out, en)
	}
	return out
}

func writeUIJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func uiError(w http.ResponseWriter, code int, e error) {
	writeUIJSON(w, code, map[string]any{"ok": false, "error": e.Error()})
}

func readUIBody(r *http.Request, v any) error {
	defer r.Body.Close()
	b, e := io.ReadAll(io.LimitReader(r.Body, uiMaxBody+1))
	if e != nil {
		return e
	}
	if len(b) > uiMaxBody {
		return errors.New("request too large")
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if e = dec.Decode(v); e != nil {
		return errors.New("invalid request")
	}
	var extra any
	if e = dec.Decode(&extra); e != io.EOF {
		return errors.New("invalid request")
	}
	return nil
}

func uiMethodAllowed(w http.ResponseWriter, r *http.Request, methods ...string) bool {
	for _, m := range methods {
		if r.Method == m {
			return true
		}
	}
	w.Header().Set("Allow", strings.Join(methods, ", "))
	uiError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	return false
}

func uiPasswordOK(password string) error {
	if len(password) > 1024 {
		return errors.New("password is too long")
	}
	return nil
}

func uiWorkContext(r *http.Request) (context.Context, string) {
	id := strings.TrimSpace(r.Header.Get("X-Fawusk-Operation"))
	if !validWebWorkID(id) {
		id = ""
	}
	ctx := r.Context()
	if id != "" {
		ctx = context.WithValue(ctx, webWorkIDKey{}, id)
	}
	return ctx, id
}

func validFormat(f string) bool {
	switch f {
	case "faw5", "faw4", "faw4-zstd", "faw4-lzma2", "faw3", "faw2", "faw1", "zip":
		return true
	}
	return false
}

func validLevel(l int) bool { return l == 1 || l == 6 || l == 9 }

// uiOwnerReport builds the limited-lines report object sent to the browser.
type uiReport struct {
	*avResult
	State        string `json:"state"`
	Label        string `json:"label"`
	Permitted    bool   `json:"permitted"`
	Summary      string `json:"summary"`
	CoverageText string `json:"coverage_line"`
}

func makeUIReport(r avResult) *uiReport {
	if r.Engine == "" {
		return nil
	}
	return &uiReport{avResult: &r, State: r.state(), Label: r.label(), Permitted: r.permitted(), Summary: r.summary(), CoverageText: avCoverageLine(r.Coverage)}
}

// ServeHTTP implements token auth for /api/, static embedded assets and the
// JSON API. The server must only be bound to loopback.
func uiHostnameLoopback(hostport string) bool {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return false
	}
	if strings.HasPrefix(h, "[") {
		end := strings.LastIndex(h, "]")
		if end <= 1 {
			return false
		}
		if end+1 < len(h) {
			if h[end+1] != ':' {
				return false
			}
		}
		h = h[1:end]
	} else if strings.Count(h, ":") == 1 {
		i := strings.LastIndex(h, ":")
		if i <= 0 {
			return false
		}
		h = h[:i]
	} else if strings.Contains(h, ":") {
		return false
	}
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func uiOriginAllowed(origin, host string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, "http") {
		return false
	}
	if !strings.EqualFold(u.Host, host) {
		return false
	}
	return uiHostnameLoopback(u.Host)
}

func (s *uiServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	// Reject DNS-rebinding Host headers and cross-origin browser requests.
	if !uiHostnameLoopback(r.Host) {
		http.Error(w, "misdirected request", http.StatusMisdirectedRequest)
		return
	}
	if !uiOriginAllowed(r.Header.Get("Origin"), r.Host) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	p := r.URL.Path
	if strings.HasPrefix(p, "/api/") {
		got := r.Header.Get("X-Fawusk-Token")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) != 1 {
			uiError(w, http.StatusForbidden, errors.New("forbidden"))
			return
		}
		s.api(w, r)
		return
	}
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
	switch p {
	case "/", "/index.html":
		s.serveAsset(w, "linuxui/index.html", "text/html; charset=utf-8")
	case "/app.js":
		s.serveAsset(w, "linuxui/app.js", "text/javascript; charset=utf-8")
	case "/style.css":
		s.serveAsset(w, "linuxui/style.css", "text/css; charset=utf-8")
	default:
		http.NotFound(w, r)
	}
}

func (s *uiServer) serveAsset(w http.ResponseWriter, name, ctype string) {
	b, e := uiFiles.ReadFile(name)
	if e != nil {
		http.NotFound(w, nil)
		return
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

func (s *uiServer) api(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/api/state":
		if !uiMethodAllowed(w, r, http.MethodGet) {
			return
		}
		cur := currentSettings()
		home, _ := os.UserHomeDir()
		writeUIJSON(w, 200, map[string]any{"ok": true, "version": appVersion, "language": cur.Language, "settings": cur, "weak_offer": weakPCShouldOffer(cur), "home": home})
	case "/api/settings":
		if !uiMethodAllowed(w, r, http.MethodPost) {
			return
		}
		var req struct {
			Language  string `json:"language"`
			CPU       int    `json:"cpu"`
			MemoryMiB int    `json:"memory_mib"`

			WeakPC       *bool `json:"weak_pc"`
			WeakPrompted *bool `json:"weak_pc_prompted"`
		}
		if e := readUIBody(r, &req); e != nil {
			uiError(w, 400, e)
			return
		}
		cur := currentSettings()
		next := appSettings{Version: 1, Language: req.Language, CPU: req.CPU, MemoryMiB: req.MemoryMiB, WeakPC: cur.WeakPC, WeakPrompted: cur.WeakPrompted}
		if req.WeakPC != nil {
			next.WeakPC = *req.WeakPC
		}
		if req.WeakPrompted != nil {
			next.WeakPrompted = *req.WeakPrompted
		}
		if next.WeakPC {
			next.WeakPrompted = true
		}
		if req.Language == "" {
			next.Language = cur.Language
		}
		if e := validSettings(next); e != nil {
			uiError(w, 400, e)
			return
		}
		if e := commitSettings(next); e != nil {
			uiError(w, 500, e)
			return
		}
		writeUIJSON(w, 200, map[string]any{"ok": true, "settings": next})
	case "/api/fs":
		if !uiMethodAllowed(w, r, http.MethodGet) {
			return
		}
		l, e := uiFSListing(r.URL.Query().Get("path"))
		if e != nil {
			uiError(w, 400, e)
			return
		}
		writeUIJSON(w, 200, map[string]any{"ok": true, "listing": l})
	case "/api/open":
		s.apiOpen(w, r)
	case "/api/pack":
		s.apiPack(w, r)
	case "/api/unpack":
		s.apiUnpack(w, r)
	case "/api/update":
		s.apiUpdate(w, r)
	case "/api/preview":
		s.apiPreview(w, r)
	case "/api/progress":
		if !uiMethodAllowed(w, r, http.MethodGet) {
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id != "" && !validWebWorkID(id) {
			uiError(w, 400, errors.New("invalid operation id"))
			return
		}
		writeUIJSON(w, 200, webWorkProgressSnapshotID(id))
	case "/api/update-check":
		if !uiMethodAllowed(w, r, http.MethodGet, http.MethodPost) {
			return
		}
		startup := r.URL.Query().Get("startup") == "1"
		writeUIJSON(w, 200, updateCheckResponse(startup))
	case "/api/update-start":
		s.apiUpdateStart(w, r)
	case "/api/update-status":
		s.apiUpdateStatus(w, r)
	case "/api/update-install":
		s.apiUpdateInstall(w, r)
	case "/api/update-snooze":
		if !uiMethodAllowed(w, r, http.MethodPost) {
			return
		}
		var req struct {
			Version string `json:"version"`
		}
		if e := readUIBody(r, &req); e != nil {
			uiError(w, 400, e)
			return
		}
		if strings.TrimSpace(req.Version) == "" {
			uiError(w, 400, errors.New("version is required"))
			return
		}
		if _, _, ok := parseUpdateVersion(strings.TrimSpace(req.Version)); !ok {
			uiError(w, 400, errors.New("invalid update version"))
			return
		}
		if e := apiSnoozeUpdate(req.Version); e != nil {
			uiError(w, 500, e)
			return
		}
		writeUIJSON(w, 200, map[string]any{"ok": true})
	case "/api/quit":
		if !uiMethodAllowed(w, r, http.MethodPost) {
			return
		}
		writeUIJSON(w, 200, map[string]any{"ok": true})
		if s.onQuit != nil {
			go s.onQuit()
		}
	default:
		uiError(w, 404, errors.New("not found"))
	}
}

func (s *uiServer) apiOpen(w http.ResponseWriter, r *http.Request) {
	if !uiMethodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Path     string `json:"path"`
		Password string `json:"password"`
	}
	if e := readUIBody(r, &req); e != nil {
		uiError(w, 400, e)
		return
	}
	if e := uiPasswordOK(req.Password); e != nil {
		uiError(w, 400, e)
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		uiError(w, 400, errors.New(tr("Выберите файл или папку")))
		return
	}
	abs, e := filepath.Abs(req.Path)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	st, e := os.Stat(abs)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	if st.IsDir() {
		l, e := uiFSListing(abs)
		if e != nil {
			uiError(w, 400, e)
			return
		}
		writeUIJSON(w, 200, map[string]any{"ok": true, "kind": "dir", "path": abs, "listing": l})
		return
	}
	if !st.Mode().IsRegular() {
		uiError(w, 400, errors.New(tr("Просмотр доступен только для обычного файла")))
		return
	}
	v, e := archiveVersion(abs)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	if v == 0 {
		a := archiveEntry{Name: filepath.Base(abs)}
		if st.Size() >= 0 {
			a.Size = uint64(st.Size())
			a.SizeKnown = true
		}
		a.Modified = st.ModTime().Unix()
		a.DateKnown = !st.ModTime().IsZero()
		writeUIJSON(w, 200, map[string]any{"ok": true, "kind": "file", "path": abs, "size": a.Size, "size_known": a.SizeKnown, "modified": a.Modified, "date_known": a.DateKnown, "file_kind": iconKind(a)})
		return
	}
	if !s.beginHeavy(w) {
		return
	}
	defer s.endHeavy()
	baseCtx, _ := uiWorkContext(r)
	ctx := withFAW4Options(baseCtx, faw4Options{Password: req.Password})
	ctx = withWebWorkProgress(ctx)
	defer endWebWorkProgressContext(ctx)
	entries, catErr := scanArchive(ctx, abs, nil)
	av := scanSecurity(ctx, abs, nil)
	resp := map[string]any{"ok": true, "kind": "archive", "path": abs, "entries": uiArchiveEntries(entries), "av": makeUIReport(av)}
	if catErr != nil {
		resp["entries_error"] = catErr.Error()
		if code := archiveErrorCode(catErr); code != "" {
			resp["entries_code"] = code
		}
	}
	writeUIJSON(w, 200, resp)
}

func (s *uiServer) apiPack(w http.ResponseWriter, r *http.Request) {
	if !uiMethodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Paths    []string `json:"paths"`
		Format   string   `json:"format"`
		Level    int      `json:"level"`
		Output   string   `json:"output"`
		SkipScan bool     `json:"skip_scan"`
		Password string   `json:"password"`
		Recovery int      `json:"recovery"`
		VolumeMB int      `json:"volume_mb"`
	}
	if e := readUIBody(r, &req); e != nil {
		uiError(w, 400, e)
		return
	}
	if len(req.Paths) == 0 || len(req.Paths) > 1000 {
		uiError(w, 400, errors.New(tr("Добавьте файлы или папку")))
		return
	}
	if !validFormat(req.Format) {
		uiError(w, 400, errors.New(tr("Неподдерживаемая версия архива")))
		return
	}
	if !validLevel(req.Level) {
		uiError(w, 400, errors.New("invalid compression level"))
		return
	}
	if req.Recovery < 0 || req.Recovery > 5 {
		uiError(w, 400, errors.New("invalid recovery percent (0..5)"))
		return
	}
	if req.VolumeMB < 0 || req.VolumeMB > 1<<20 {
		uiError(w, 400, errors.New("invalid volume size"))
		return
	}
	if (req.Recovery > 0 || req.VolumeMB > 0) && !strings.HasPrefix(req.Format, "faw4") && req.Format != "faw5" {
		uiError(w, 400, errors.New("recovery and volumes are supported only by FAW 4"))
		return
	}
	if req.Password != "" && !strings.HasPrefix(req.Format, "faw4") && req.Format != "faw5" {
		uiError(w, 400, errors.New("password is supported only by FAW 4 and FAW 5"))
		return
	}
	if len(req.Password) > 1024 {
		uiError(w, 400, errors.New("password is too long"))
		return
	}
	inputs := make([]string, 0, len(req.Paths))
	for _, p := range req.Paths {
		if strings.TrimSpace(p) == "" {
			uiError(w, 400, errors.New(tr("Выберите файл или папку")))
			return
		}
		abs, e := filepath.Abs(p)
		if e != nil {
			uiError(w, 400, e)
			return
		}
		if _, e = os.Lstat(abs); e != nil {
			uiError(w, 400, e)
			return
		}
		inputs = append(inputs, abs)
	}
	if strings.TrimSpace(req.Output) == "" {
		ext := ".faw"
		if req.Format == "zip" {
			ext = ".zip"
		}
		uiError(w, 400, fmt.Errorf(tr("Имя архива должно заканчиваться на .%s"), strings.TrimPrefix(ext, ".")))
		return
	}
	out, e := filepath.Abs(req.Output)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	ext := ".faw"
	if req.Format == "zip" {
		ext = ".zip"
	}
	if !strings.EqualFold(filepath.Ext(out), ext) {
		uiError(w, 400, fmt.Errorf(tr("Имя архива должно заканчиваться на .%s"), strings.TrimPrefix(ext, ".")))
		return
	}
	if _, e = os.Lstat(out); e == nil {
		uiError(w, 400, errors.New(tr("Файл назначения уже существует; выберите другое имя")))
		return
	} else if !os.IsNotExist(e) {
		uiError(w, 400, e)
		return
	}
	if st, e := os.Stat(filepath.Dir(out)); e != nil || !st.IsDir() {
		uiError(w, 400, errors.New(tr("Папка назначения недоступна")))
		return
	}
	if !s.beginHeavy(w) {
		return
	}
	defer s.endHeavy()
	baseFormat, _ := faw4FormatToken(req.Format)
	baseCtx, _ := uiWorkContext(r)
	pctx := withPackFormat(baseCtx, req.Format, req.Password, req.Recovery, req.VolumeMB)
	pctx = withWebWorkProgress(pctx)
	defer endWebWorkProgressContext(pctx)
	res, e := packWithScanChoice(pctx, inputs, out, baseFormat, req.Level, !req.SkipScan, nil)
	output := out
	volumes := 0
	if e == nil && req.Format == "faw5" {
		volumes = faw5.VolumeCount(out)
		if volumes > 0 {
			output = faw5.VolumePaths(out, volumes)[0]
		}
	}
	resp := map[string]any{"ok": e == nil, "output": output, "skip_scan": req.SkipScan}
	if volumes > 0 {
		resp["volumes"] = volumes
	}
	if e != nil {
		resp["error"] = e.Error()
	}
	if res != nil {
		resp["av"] = makeUIReport(*res)
	}
	if e == nil && req.Format == "faw5" {
		if st, se := faw5ArchiveStats(withFAW5Password(context.Background(), req.Password), out); se == nil {
			resp["faw5"] = map[string]any{
				"files": st.Files, "dirs": st.Dirs, "raw_bytes": st.RawBytes,
				"unique_bytes": st.UniqueBytes, "unique_chunks": st.UniqueChunks,
				"stored_bytes": st.StoredBytes, "dedup_saved": st.DedupSaved,
			}
		}
	}
	writeUIJSON(w, 200, resp)
}

func (s *uiServer) apiUnpack(w http.ResponseWriter, r *http.Request) {
	if !uiMethodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Path       string             `json:"path"`
		Dest       string             `json:"dest"`
		Selected   []extractionChoice `json:"selected"`
		Password   string             `json:"password"`
		MaxFiles   int                `json:"max_files"`
		MaxTotalMB int                `json:"max_total_mb"`
		MaxEntryMB int                `json:"max_entry_mb"`
		MaxDepth   int                `json:"max_depth"`
	}
	if e := readUIBody(r, &req); e != nil {
		uiError(w, 400, e)
		return
	}
	if e := uiPasswordOK(req.Password); e != nil {
		uiError(w, 400, e)
		return
	}
	abs, e := filepath.Abs(req.Path)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	st, se := os.Stat(abs)
	if se != nil {
		uiError(w, 400, se)
		return
	}
	if !st.Mode().IsRegular() {
		uiError(w, 400, errors.New(tr("Файл не является архивом")))
		return
	}
	version, ve := archiveVersion(abs)
	if ve != nil || version == 0 {
		uiError(w, 400, errors.New(tr("Файл не является архивом")))
		return
	}
	if strings.TrimSpace(req.Dest) == "" {
		uiError(w, 400, errors.New(tr("Папка назначения недоступна")))
		return
	}
	dest, e := filepath.Abs(req.Dest)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	if _, e = os.Lstat(dest); e == nil {
		uiError(w, 400, errors.New(tr("Папка назначения уже существует; выберите новую")))
		return
	} else if !os.IsNotExist(e) {
		uiError(w, 400, e)
		return
	}
	if st, e := os.Stat(filepath.Dir(dest)); e != nil || !st.IsDir() {
		uiError(w, 400, errors.New(tr("Папка назначения недоступна")))
		return
	}
	limits := defaultExtractLimits()
	if req.MaxFiles < 0 || req.MaxFiles > maxFiles || req.MaxTotalMB < 0 || req.MaxTotalMB > int(maxTotal>>20) || req.MaxEntryMB < 0 || req.MaxEntryMB > int(maxSingle>>20) || req.MaxDepth < 0 || req.MaxDepth > 1024 {
		uiError(w, 400, errors.New(tr("Недопустимый лимит распаковки")))
		return
	}
	if req.MaxFiles > 0 {
		limits.MaxFiles = req.MaxFiles
	}
	if req.MaxTotalMB > 0 {
		limits.MaxTotalBytes = uint64(req.MaxTotalMB) << 20
	}
	if req.MaxEntryMB > 0 {
		limits.MaxEntryBytes = uint64(req.MaxEntryMB) << 20
	}
	if req.MaxDepth > 0 {
		limits.MaxDepth = req.MaxDepth
	}
	if !limits.isDefault() && version >= 1 && version <= 4 {
		uiError(w, 400, errors.New(tr("Лимиты распаковки поддерживаются для FAW 5, ZIP и внешних архивов")))
		return
	}
	if !s.beginHeavy(w) {
		return
	}
	defer s.endHeavy()
	var res avResult
	baseCtx, _ := uiWorkContext(r)
	uctx := withExtractLimits(withFAW4Options(baseCtx, faw4Options{Password: req.Password}), limits)
	uctx = withWebWorkProgress(uctx)
	defer endWebWorkProgressContext(uctx)
	if len(req.Selected) > 0 {
		res, e = secureUnpackSelected(uctx, abs, dest, req.Selected, nil, nil)
	} else {
		res, e = secureUnpack(uctx, abs, dest, nil)
	}
	resp := map[string]any{"ok": e == nil, "dest": dest, "av": makeUIReport(res)}
	if e != nil {
		resp["error"] = e.Error()
		if code := archiveErrorCode(e); code != "" {
			resp["code"] = code
		}
	}
	writeUIJSON(w, 200, resp)
}

var uiPreviewInlineExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".bmp": true, ".webp": true, ".tif": true, ".tiff": true, ".mp4": true, ".webm": true, ".mkv": true, ".avi": true, ".mov": true, ".m4v": true, ".mp3": true, ".wav": true, ".flac": true, ".ogg": true, ".txt": true, ".md": true, ".csv": true, ".pdf": true}

// apiPreview extracts only the selected entry into a private temp directory,
// checks that CustomAV permits the archive and that the file passes the safe
// preview policy, then streams the bytes to the browser for inline viewing or
// download. The entry is never executed.
func (s *uiServer) apiPreview(w http.ResponseWriter, r *http.Request) {
	if !uiMethodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Path     string `json:"path"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if e := readUIBody(r, &req); e != nil {
		uiError(w, 400, e)
		return
	}
	if e := uiPasswordOK(req.Password); e != nil {
		uiError(w, 400, e)
		return
	}
	if e := previewAllowed(req.Name); e != nil {
		uiError(w, 403, e)
		return
	}
	abs, e := filepath.Abs(req.Path)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	st, se := os.Stat(abs)
	if se != nil {
		uiError(w, 400, se)
		return
	}
	if !st.Mode().IsRegular() {
		uiError(w, 400, errors.New(tr("Просмотр доступен только для обычного файла")))
		return
	}
	if !s.beginHeavy(w) {
		return
	}
	defer s.endHeavy()
	ctx := withFAW4Options(r.Context(), faw4Options{Password: req.Password})
	av := scanSecurity(ctx, abs, nil)
	if !av.permitted() {
		uiError(w, 403, fmt.Errorf("CustomAV: %s", av.label()))
		return
	}
	root, e := os.MkdirTemp("", "fawusk-view-*")
	if e != nil {
		uiError(w, 500, e)
		return
	}
	defer os.RemoveAll(root)
	content := filepath.Join(root, "content")
	pctx := context.WithValue(ctx, selectionKey{}, req.Name)
	if e = unpack(pctx, abs, content, nil); e != nil {
		uiError(w, 400, e)
		return
	}
	p := filepath.Join(content, filepath.FromSlash(req.Name))
	if e = validatePreviewContext(pctx, p); e != nil {
		uiError(w, 403, e)
		return
	}
	f, e := os.Open(p)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	defer f.Close()
	fst, e := f.Stat()
	if e != nil {
		uiError(w, 500, e)
		return
	}
	if fst.Size() > previewResponseLimit {
		uiError(w, http.StatusRequestEntityTooLarge, errors.New(tr("Просмотр ограничен 1 ГиБ")))
		return
	}
	ext := strings.ToLower(filepath.Ext(p))
	ctype := mime.TypeByExtension(ext)
	if ctype == "" {
		if ext == ".md" || ext == ".csv" || ext == ".txt" {
			ctype = "text/plain; charset=utf-8"
		} else {
			ctype = "application/octet-stream"
		}
	}
	disposition := "attachment"
	if uiPreviewInlineExt[ext] {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", ctype)
	base := strings.NewReplacer(`"`, "", "\r", "", "\n", "").Replace(filepath.Base(p))
	cd := mime.FormatMediaType(disposition, map[string]string{"filename": base})
	if cd == "" {
		cd = disposition + `; filename="` + base + `"`
	}
	w.Header().Set("Content-Disposition", cd)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.FormatInt(fst.Size(), 10))
	writePreviewStream(w, r, f, previewResponseLimit)
}

// serve starts the HTTP server on an already bound listener.
func (s *uiServer) serve(ln net.Listener) error {
	srv := &http.Server{
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		BaseContext:       func(net.Listener) context.Context { return s.baseCtx },
	}
	s.mu.Lock()
	s.srv = srv
	s.mu.Unlock()
	err := srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *uiServer) shutdown() {
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Lock()
	srv := s.srv
	s.mu.Unlock()
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		_ = srv.Close()
	}
}

func (s *uiServer) beginHeavy(w http.ResponseWriter) bool {
	if s.heavy == nil {
		return true
	}
	select {
	case s.heavy <- struct{}{}:
		return true
	default:
		writeUIJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"code":  "server_busy",
			"error": tr("Сервер занят другой операцией. Дождитесь завершения или отмените её."),
		})
		return false
	}
}

func (s *uiServer) endHeavy() {
	if s.heavy != nil {
		<-s.heavy
	}
}

func writePreviewStream(w http.ResponseWriter, r *http.Request, f *os.File, limit int64) {
	rc := http.NewResponseController(w)
	buf := make([]byte, 64*1024)
	var sent int64
	for {
		if r.Context().Err() != nil {
			return
		}
		_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
		n, err := f.Read(buf)
		if n > 0 {
			remain := limit + 1 - sent
			if remain <= 0 {
				return
			}
			if int64(n) > remain {
				n = int(remain)
			}
			if _, werr := w.Write(buf[:n]); werr != nil {
				return
			}
			sent += int64(n)
			if sent > limit {
				return
			}
		}
		if err != nil {
			return
		}
	}
}
