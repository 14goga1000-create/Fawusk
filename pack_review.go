package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
)

type packReview struct {
	Inputs         []string
	Output, Format string
	Level          int
	Selected       bool
	Files, Folders int
	Bytes          int64
	F4             faw4Options
}

func preparePackReview(ctx context.Context, inputs []string, out, format string, level int, selected bool) (*packReview, error) {
	r := &packReview{Inputs: append([]string(nil), inputs...), Output: out, Format: format, Level: level, Selected: selected}
	if format == "faw" || strings.HasPrefix(format, "faw4") {
		items, total, e := planFAW4(ctx, inputs, out)
		if e != nil {
			return nil, e
		}
		r.Bytes = total
		for _, a := range items {
			if a.info.IsDir() {
				r.Folders++
			} else {
				r.Files++
			}
		}
		return r, nil
	}
	items, total, e := plan(ctx, inputs, out)
	if e != nil {
		return nil, e
	}
	r.Bytes = total
	for _, a := range items {
		if a.info.IsDir() {
			r.Folders++
		} else {
			r.Files++
		}
	}
	return r, nil
}
func (r *packReview) summary() string {
	scope := tr("Текущая папка или открытый файл")
	if r.Selected {
		scope = tr("Выделенные элементы")
	}
	names := make([]string, 0, len(r.Inputs))
	for i, p := range r.Inputs {
		if i == 8 {
			names = append(names, tr("Остальные выбранные элементы также будут включены."))
			break
		}
		names = append(names, filepath.Base(p))
	}
	return fmt.Sprintf(tr("Источник: %s\nФайлы: %d · папки: %d\nРазмер исходных данных: %s\nФормат: %s\n\n%s\n\nСохранить: %s"), scope, r.Files, r.Folders, formatBytes(uint64(max(0, r.Bytes))), strings.ToUpper(r.Format), strings.Join(names, "\n"), r.Output)
}
