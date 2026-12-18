package main

import (
	"context"
	"errors"
	"strings"
)

// Selective extraction filters publication only. Every outer entry is still
// decoded, integrity checked and scanned by secureUnpack, including unselected
// entries. This is not selected-only approval and does not bypass AV quotas.
type extractionChoice struct {
	Name      string
	Directory bool
}
type extractionChoicesKey struct{}
type extractionFilter struct {
	choices        []extractionChoice
	seen           []bool
	exact          map[string]int
	hasDirectories bool
}

func makeExtractionFilter(ctx context.Context) *extractionFilter {
	choices, _ := ctx.Value(extractionChoicesKey{}).([]extractionChoice)
	if len(choices) == 0 {
		return nil
	}
	f := &extractionFilter{choices: choices, seen: make([]bool, len(choices)), exact: make(map[string]int, len(choices))}
	for i, a := range choices {
		f.exact[a.Name] = i
		if a.Directory {
			f.hasDirectories = true
		}
	}
	return f
}
func (f *extractionFilter) matches(name string, record bool) bool {
	if f == nil {
		return true
	}
	name = strings.TrimSuffix(name, "/")
	ok := false
	if i, found := f.exact[name]; found {
		ok = true
		if record {
			f.seen[i] = true
		}
	}
	if f.hasDirectories {
		for n := strings.LastIndexByte(name, '/'); n >= 0; n = strings.LastIndexByte(name[:n], '/') {
			if i, found := f.exact[name[:n]]; found && f.choices[i].Directory {
				ok = true
				if record {
					f.seen[i] = true
				}
			}
		}
	}
	return ok
}
func checkedExtractionChoices(choices []extractionChoice) ([]extractionChoice, error) {
	if len(choices) == 0 || len(choices) > maxFiles {
		return nil, errors.New(tr("Выберите файлы или папки для распаковки"))
	}
	out := make([]extractionChoice, 0, len(choices))
	seen := map[string]bool{}
	for _, a := range choices {
		n, e := safeName(a.Name)
		if e != nil {
			return nil, e
		}
		a.Name = n
		if !seen[n] {
			out = append(out, a)
			seen[n] = true
		}
	}
	return out, nil
}
func secureUnpackSelected(ctx context.Context, p, dest string, choices []extractionChoice, consent *avConsent, progress report) (avResult, error) {
	checked, e := checkedExtractionChoices(choices)
	if e != nil {
		return avResult{}, e
	}
	ctx = context.WithValue(ctx, extractionChoicesKey{}, checked)
	if consent != nil {
		return secureUnpackWithConsent(ctx, p, dest, *consent, progress)
	}
	return secureUnpack(ctx, p, dest, progress)
}
