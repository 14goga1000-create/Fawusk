package main

import (
	"context"
	"errors"
	"strings"
)

// extractLimits bounds extraction of untrusted archives. Zero values mean
// "use the built-in safe default".
type extractLimits struct {
	MaxFiles      int
	MaxTotalBytes uint64
	MaxEntryBytes uint64
	MaxDepth      int
}

const defaultExtractDepth = 64

type extractLimitsKey struct{}

func defaultExtractLimits() extractLimits {
	return extractLimits{
		MaxFiles:      maxFiles,
		MaxTotalBytes: maxTotal,
		MaxEntryBytes: maxSingle,
		MaxDepth:      defaultExtractDepth,
	}
}

func (l extractLimits) normalized() extractLimits {
	d := defaultExtractLimits()
	if l.MaxFiles <= 0 {
		l.MaxFiles = d.MaxFiles
	}
	if l.MaxTotalBytes == 0 {
		l.MaxTotalBytes = d.MaxTotalBytes
	}
	if l.MaxEntryBytes == 0 {
		l.MaxEntryBytes = d.MaxEntryBytes
	}
	if l.MaxDepth <= 0 {
		l.MaxDepth = d.MaxDepth
	}
	return l
}

func (l extractLimits) isDefault() bool {
	l = l.normalized()
	return l == defaultExtractLimits()
}

func withExtractLimits(ctx context.Context, l extractLimits) context.Context {
	return context.WithValue(ctx, extractLimitsKey{}, l.normalized())
}

func extractLimitsFrom(ctx context.Context) extractLimits {
	if ctx != nil {
		if l, ok := ctx.Value(extractLimitsKey{}).(extractLimits); ok {
			return l.normalized()
		}
	}
	return defaultExtractLimits()
}

func archivePathDepth(name string) int {
	name = strings.Trim(name, "/")
	if name == "" {
		return 0
	}
	return strings.Count(name, "/") + 1
}

func (l extractLimits) checkDepth(name string) error {
	if archivePathDepth(name) > l.MaxDepth {
		return errors.New(tr("Слишком глубокая структура архива"))
	}
	return nil
}

func (l extractLimits) filesError() error {
	if l.MaxFiles == maxFiles {
		return errors.New(tr("Лимит alpha: 100 000 элементов"))
	}
	return errors.New(tr("Превышен заданный лимит распаковки"))
}

func (l extractLimits) sizeError() error {
	if l.MaxEntryBytes == maxSingle && l.MaxTotalBytes == maxTotal {
		return errors.New(tr("Превышен безопасный лимит распаковки: 8 ГиБ/файл, 20 ГиБ/архив"))
	}
	return errors.New(tr("Превышен заданный лимит распаковки"))
}
