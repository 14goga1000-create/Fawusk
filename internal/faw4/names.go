package faw4

import (
	"errors"
	"path"
	"strings"
)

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
