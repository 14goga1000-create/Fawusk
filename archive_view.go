package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fawusk/security/fawsecurity"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type discardCloser struct{ io.Writer }

func (discardCloser) Close() error { return nil }

type previewWriter struct {
	io.WriteCloser
	bytes uint64
}

func (w *previewWriter) Write(p []byte) (int, error) {
	if uint64(len(p)) > previewLimit-w.bytes {
		return 0, errors.New(tr("Просмотр ограничен 1 ГиБ"))
	}
	n, e := w.WriteCloser.Write(p)
	w.bytes += uint64(n)
	return n, e
}

type extractionSink struct {
	stage, dest, selected string
	selectedSeen          bool
	directoryTimes        map[string]time.Time
	security              *avRun
	ctx                   context.Context
	filter                *extractionFilter
}

func newExtractionSink(ctx context.Context, dest string) (*extractionSink, error) {
	s := &extractionSink{dest: dest, ctx: ctx, security: avFromContext(ctx), filter: makeExtractionFilter(ctx)}
	if dest == "" {
		s.filter = nil // Read-only/nested scans do not inherit output selection.
		return s, nil
	}
	if _, e := os.Lstat(dest); e == nil {
		return nil, errors.New(tr("Папка назначения уже существует; выберите новую"))
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	parent := filepath.Dir(dest)
	if e := ensureParents(parent); e != nil {
		return nil, e
	}
	var e error
	s.stage, e = os.MkdirTemp(parent, ".fawusk-unpack-*")
	return s, e
}
func (s *extractionSink) cleanup() {
	if s.stage != "" {
		os.RemoveAll(s.stage)
	}
}
func (s *extractionSink) directory(name string) error {
	if (s.security != nil || entryFactory(s.ctx) != nil) && fawsecurity.UnsafePath(name) {
		return errors.New(tr("CustomAV Faw Edition: опасное имя папки"))
	}
	if s.security != nil {
		s.security.nameSignals(name)
	}
	if !s.filter.matches(name, true) || s.stage == "" || s.selected != "" {
		return nil
	}
	return os.MkdirAll(filepath.Join(s.stage, filepath.FromSlash(name)), 0700)
}
func (s *extractionSink) file(name string) (io.WriteCloser, error) {
	if (s.security != nil || entryFactory(s.ctx) != nil) && fawsecurity.UnsafePath(name) {
		return nil, errors.New(tr("CustomAV Faw Edition: опасное имя файла"))
	}
	if s.selected != "" && s.selected == name {
		s.selectedSeen = true
	}
	if factory := entryFactory(s.ctx); factory != nil && (s.selected == "" || s.selected == name) {
		return factory(name)
	}
	if s.security != nil && (s.selected == "" || s.selected == name) {
		// Re-enter only the ordinary writer branch, then attach an in-memory scanner.
		plain := *s
		plain.security = nil
		target, e := plain.file(name)
		if e != nil {
			return nil, e
		}
		scan, e := s.security.file(name, 0)
		if e != nil {
			target.Close()
			return nil, e
		}
		return &avTeeWriter{target: target, scan: scan}, nil
	}

	if !s.filter.matches(name, true) || s.stage == "" || s.selected != "" && s.selected != name {
		return discardCloser{io.Discard}, nil
	}
	target := filepath.Join(s.stage, filepath.FromSlash(name))
	if e := os.MkdirAll(filepath.Dir(target), 0700); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e == nil && s.selected != "" {
		return &previewWriter{WriteCloser: f}, nil
	}
	return f, e
}
func (s *extractionSink) timestamp(name string, t time.Time) {
	if s.stage != "" && s.filter.matches(name, false) && (s.selected == "" || s.selected == name) {
		os.Chtimes(filepath.Join(s.stage, filepath.FromSlash(name)), t, t)
	}
}
func (s *extractionSink) directoryTimestamp(name string, t time.Time) {
	if s.stage != "" && s.filter.matches(name, false) && s.selected == "" {
		if s.directoryTimes == nil {
			s.directoryTimes = map[string]time.Time{}
		}
		s.directoryTimes[name] = t
	}
}
func (s *extractionSink) publish(ctx context.Context) error {
	if e := check(ctx); e != nil {
		return e
	}
	if s.selected != "" && !s.selectedSeen {
		return errors.New(tr("Файл отсутствует в архиве"))
	}
	if s.filter != nil {
		for _, seen := range s.filter.seen {
			if !seen {
				return errors.New(tr("Выбранный элемент отсутствует в архиве"))
			}
		}
	}
	if s.security != nil {
		s.security.result.IntegrityOK = true
	}
	if gate, ok := ctx.Value(avPublishGateKey{}).(avPublishGate); ok {
		if e := gate(s.stage); e != nil {
			return e
		}
	}
	if s.security != nil && s.stage != "" {
		if e := s.security.requirePermit(); e != nil {
			return e
		}
	}

	if s.stage == "" {
		return nil
	}
	for name, t := range s.directoryTimes {
		os.Chtimes(filepath.Join(s.stage, filepath.FromSlash(name)), t, t)
	}
	return publishDirectory(s.stage, s.dest)
}
func archiveVersion(p string) (int, error) {
	f, e := os.Open(faw4FirstInputFile(p))
	if e != nil {
		return 0, e
	}
	defer f.Close()
	var h [10]byte
	n, e := io.ReadFull(f, h[:])
	if n >= 10 && equalBytes(h[:8], fawMagic[:]) {
		// FAW 5 stores the version in one byte and flags in the next byte,
		// so the low byte must be read without folding flags into the version.
		if h[8] == 5 {
			return 5, nil
		}
		v := int(binary.LittleEndian.Uint16(h[8:10]))
		if v < 1 || v > 4 {
			return 0, errors.New(tr("Неподдерживаемая версия архива"))
		}
		return v, nil
	}
	ext := strings.ToLower(filepath.Ext(p))
	if ext == ".faw" {
		return 0, errors.New(tr("Файл .faw не имеет корректной сигнатуры"))
	}
	head := make([]byte, 512)
	n, re := f.ReadAt(head, 0)
	if re != nil && re != io.EOF {
		return 0, re
	}
	return detectExternalKind(f, head[:n], ext), nil
}
func scanArchive(ctx context.Context, p string, progress report) ([]archiveEntry, error) {
	version, e := archiveVersion(p)
	if e != nil {
		return nil, e
	}
	var result []archiveEntry
	visit := func(a archiveEntry) { result = append(result, a) }
	switch {
	case version == archiveZIP:
		return scanZipCatalogue(ctx, p, progress)
	case version > 0:
		switch version {
		case 1:
			e = walkLegacy(ctx, p, "", progress, visit)
		case 2:
			e = walkFAW2(ctx, p, "", progress, visit)
		case 3:
			if indexed(p) {
				e = walkIndexed(ctx, p, "", progress, visit)
			} else {
				e = walkFAW3(ctx, p, "", progress, visit)
			}
		case 4:
			e = walkFAW4(ctx, p, "", progress, visit)
		case 5:
			e = walkFAW5(ctx, p, "", progress, visit)
		default:
			e = errors.New(tr("Неподдерживаемая версия архива"))
		}
	case supportedExternal(version):
		return scanExternalCatalogue(ctx, p, version, progress)
	default:
		e = errors.New(tr("Неподдерживаемая версия архива"))
	}
	if e != nil {
		return nil, e
	}
	return result, nil
}
func archiveChildren(entries []archiveEntry, prefix string) []archiveEntry {
	rows := map[string]archiveEntry{}
	for _, a := range entries {
		if !strings.HasPrefix(a.Name, prefix) {
			continue
		}
		rel := strings.TrimPrefix(a.Name, prefix)
		if rel == "" {
			continue
		}
		first, rest, found := strings.Cut(rel, "/")
		_ = rest
		name := prefix + first
		if found {
			if _, ok := rows[name]; !ok {
				rows[name] = archiveEntry{Name: name, Directory: true}
			}
			continue
		}
		rows[name] = a
	}
	out := make([]archiveEntry, 0, len(rows))
	for _, a := range rows {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Directory != out[j].Directory {
			return out[i].Directory
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

type nameGuard struct {
	byteLimit       uint64
	explicit, types map[string]bool
	canonical       map[string]string
	bytes           uint64
}

func newNameGuard() *nameGuard {
	return &nameGuard{explicit: map[string]bool{}, types: map[string]bool{}, canonical: map[string]string{}}
}
func (g *nameGuard) validate(name string, directory bool) error {
	g.bytes += uint64(len(name))
	limit := g.byteLimit
	if limit == 0 {
		limit = fawMaxNames
	}
	if g.bytes > limit {
		return errors.New(tr("Превышен лимит имён FAW"))
	}
	clean, e := safeName(name)
	if e != nil {
		return e
	}
	if clean != name {
		return errors.New(tr("Неверный путь FAW"))
	}
	key := strings.ToLower(name)
	if g.explicit[key] {
		return errors.New(tr("Дублирующийся путь FAW"))
	}
	if old, exists := g.types[key]; exists && old != directory {
		return errors.New(tr("Конфликт файлов и папок FAW"))
	}
	g.explicit[key] = true
	g.types[key] = directory
	for p := name; p != "."; p = path.Dir(p) {
		k := strings.ToLower(p)
		if old, exists := g.canonical[k]; exists && old != p {
			return errors.New(tr("Неоднозначный регистр пути FAW"))
		}
		if _, exists := g.canonical[k]; !exists && len(g.canonical) >= maxFiles {
			return errors.New(tr("Превышен лимит компонентов путей"))
		}
		g.canonical[k] = p
		if p != name {
			if dir, exists := g.types[k]; exists && !dir {
				return errors.New(tr("Файл используется как папка FAW"))
			}
			g.types[k] = true
		}
	}
	return nil
}
