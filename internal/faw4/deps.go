package faw4

// Shared types, pure helpers and root-service hooks for the FAW 4 subsystem.
// Root aliases Entry/Report/EntryVisitor and installs the stateful hooks from
// faw4_bridge.go; standalone package tests use the defaults here.

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"fawusk/internal/l10n"
)

// Entry is the neutral archive entry exchanged with the root package.
type Entry struct {
	Name      string
	Size      uint64
	Directory bool
	SizeKnown bool
	Modified  int64
	DateKnown bool
	Mode      uint32
	Symlink   bool
	Link      string
}

type archiveEntry = Entry
type EntryVisitor func(Entry)
type entryVisitor = EntryVisitor
type Report func(int, string)
type report = Report

func tr(s string) string { return l10n.T(s) }

const (
	MaxFiles            = 100000
	MaxTotal     uint64 = 20 << 30
	MaxSingle    uint64 = 8 << 30
	MaxNames            = 16 << 20
	maxFiles            = MaxFiles
	maxTotal            = MaxTotal
	maxSingle           = MaxSingle
	fawMaxNames         = MaxNames
	previewLimit        = 1 << 30
)

var FAWMagic = [8]byte{'F', 'A', 'W', 'U', 'S', 'K', '\r', '\n'}
var fawMagic = FAWMagic

func check(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := range a {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

func isLink(info os.FileInfo) bool {
	return info.Mode()&(os.ModeSymlink|os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0
}

// Portable paths deliberately reject Windows aliases and ambiguous names.
func safeName(name string) (string, error) {
	if !utf8.ValidString(name) || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") || len(name) > 3000 {
		return "", errors.New(tr("Недопустимый путь в архиве"))
	}
	trimmed := strings.TrimSuffix(name, "/")
	if strings.Count(trimmed, "/") > 127 {
		return "", errors.New(tr("Слишком глубокий путь"))
	}
	if trimmed == "" {
		return "", errors.New(tr("Пустой путь в архиве"))
	}
	for _, p := range strings.Split(trimmed, "/") {
		if p == "" || p == "." || p == ".." || strings.HasSuffix(p, ".") || strings.HasSuffix(p, " ") || strings.ContainsAny(p, "<>\"|?*") {
			return "", fmt.Errorf(tr("Опасное имя: %q"), name)
		}
		for _, r := range p {
			if r < 32 || r == 127 {
				return "", fmt.Errorf(tr("Управляющий символ: %q"), name)
			}
		}
		base := strings.ToUpper(strings.TrimRight(strings.SplitN(p, ".", 2)[0], " ."))
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || base == "CONIN$" || base == "CONOUT$" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') || base == "COM¹" || base == "COM²" || base == "COM³" || base == "LPT¹" || base == "LPT²" || base == "LPT³" {
			return "", fmt.Errorf(tr("Зарезервированное имя Windows: %q"), name)
		}
	}
	return trimmed, nil
}

func putU(w io.Writer, n uint64) error {
	var b [10]byte
	k := binary.PutUvarint(b[:], n)
	_, e := w.Write(b[:k])
	return e
}

func ensureParents(path string) error {
	abs, e := filepath.Abs(path)
	if e != nil {
		return e
	}
	for p := abs; ; p = filepath.Dir(p) {
		info, e := os.Lstat(p)
		if e != nil {
			return e
		}
		if !info.IsDir() || isLink(info) || platformUnsafe(p, info) {
			return errors.New(tr("Папка назначения или родитель — ссылка / junction"))
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return nil
}

func zstdWindowFor(total, maxWindow uint64) int {
	w := uint64(64 << 10)
	for w < total && w < maxWindow {
		w <<= 1
	}
	if w > maxWindow {
		w = maxWindow
	}
	return int(w)
}

// Settings is the subset of root app settings needed by FAW 4 scheduling.
type Settings struct {
	CPU       int
	MemoryMiB int
}

var settingsProvider = func() Settings { return Settings{MemoryMiB: 1024} }

func currentSettings() Settings { return settingsProvider() }

func effectiveCPU(s Settings, available int) int {
	n := s.CPU
	if n == 0 {
		n = available
	}
	return max(1, min(n, max(1, available)))
}

func progressPhase(label string) string {
	if strings.HasPrefix(label, tr("Упаковка: ")) {
		return "pack"
	}
	return "read"
}

func emitWorkProgress(ctx context.Context, phase string, done, total int64) {
	emitWorkProgressFn(ctx, phase, done, total)
}

// copying tracks progress and cancellation for streaming copies.
type copying struct {
	ctx         context.Context
	done, total int64
	label       string
	report      report
	last        time.Time
}

func (c *copying) Write(p []byte) (int, error) {
	if e := check(c.ctx); e != nil {
		return 0, e
	}
	c.done += int64(len(p))
	if time.Since(c.last) > 120*time.Millisecond {
		n := 0
		if c.total > 0 {
			n = int(c.done * 100 / c.total)
		}
		if n > 99 {
			n = 99
		}
		emitWorkProgress(c.ctx, progressPhase(c.label), c.done, c.total)
		c.report(n, c.label)
		c.last = time.Now()
	}
	return len(p), nil
}
