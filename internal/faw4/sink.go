package faw4

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Sink is the extraction destination used by walkFAW4. The root package
// adapts its extractionSink (filters, CustomAV, preview) through Hooks.
type Sink interface {
	Stage() string
	Selected() string
	SetSelected(name string)
	FilterMatches(name string, directory bool) bool
	HasFilter() bool
	HasSecurity() bool
	SecurityNameSignals(name string)
	EntryFactoryActive() bool
	Directory(name string) error
	File(name string) (io.WriteCloser, error)
	Timestamp(name string, t time.Time)
	DirectoryTimestamp(name string, t time.Time)
	Publish(ctx context.Context) error
	Cleanup()
}

type extractionSink = Sink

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

type defaultSink struct {
	stage, dest, selected string
	selectedSeen          bool
	directoryTimes        map[string]time.Time
	ctx                   context.Context
}

func newDefaultSink(ctx context.Context, dest string) (*defaultSink, error) {
	s := &defaultSink{dest: dest, ctx: ctx}
	if dest == "" {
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

func (s *defaultSink) Stage() string                   { return s.stage }
func (s *defaultSink) Selected() string                { return s.selected }
func (s *defaultSink) SetSelected(name string)         { s.selected = name }
func (s *defaultSink) FilterMatches(string, bool) bool { return true }
func (s *defaultSink) HasFilter() bool                 { return false }
func (s *defaultSink) HasSecurity() bool               { return false }
func (s *defaultSink) SecurityNameSignals(string)      {}
func (s *defaultSink) EntryFactoryActive() bool        { return false }

func (s *defaultSink) Cleanup() {
	if s.stage != "" {
		os.RemoveAll(s.stage)
	}
}

func (s *defaultSink) Directory(name string) error {
	if s.stage == "" || s.selected != "" {
		return nil
	}
	return os.MkdirAll(filepath.Join(s.stage, filepath.FromSlash(name)), 0700)
}

func (s *defaultSink) File(name string) (io.WriteCloser, error) {
	if s.selected != "" && s.selected == name {
		s.selectedSeen = true
	}
	if s.stage == "" || s.selected != "" && s.selected != name {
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

func (s *defaultSink) Timestamp(name string, t time.Time) {
	if s.stage != "" && (s.selected == "" || s.selected == name) {
		os.Chtimes(filepath.Join(s.stage, filepath.FromSlash(name)), t, t)
	}
}

func (s *defaultSink) DirectoryTimestamp(name string, t time.Time) {
	if s.stage != "" && s.selected == "" {
		if s.directoryTimes == nil {
			s.directoryTimes = map[string]time.Time{}
		}
		s.directoryTimes[name] = t
	}
}

func (s *defaultSink) Publish(ctx context.Context) error {
	if e := check(ctx); e != nil {
		return e
	}
	if s.selected != "" && !s.selectedSeen {
		return errors.New(tr("Файл отсутствует в архиве"))
	}
	if s.stage == "" {
		return nil
	}
	for name, t := range s.directoryTimes {
		os.Chtimes(filepath.Join(s.stage, filepath.FromSlash(name)), t, t)
	}
	return publishDirectory(s.stage, s.dest)
}
