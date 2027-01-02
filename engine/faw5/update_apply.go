package faw5

import (
	"engine/v2/internal/errfmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
)

func (b *updBuilder) applyChanges(changes []Change) error {
	for i, ch := range changes {
		var err error
		switch ch.Kind {
		case ChangeAdd:
			err = b.applyAdd(ch)
		case ChangeReplace:
			err = b.applyReplace(ch)
		case ChangeDelete:
			err = b.applyDelete(ch)
		case ChangeRename:
			err = b.applyRename(ch)
		default:
			err = errfmt.Errorf("faw5: unknown change kind %d", ch.Kind)
		}
		if err != nil {
			return errfmt.Errorf("faw5: change %d: %w", i, err)
		}
	}
	return b.validateTree()
}

func (b *updBuilder) applyAdd(ch Change) error {
	if ch.Source == "" {
		return errfmt.Errorf("faw5: add source is empty")
	}
	target := ch.Path
	if target == "" {
		target = path.Base(strings.ReplaceAll(ch.Source, "\\", "/"))
	}
	if err := validName(target); err != nil {
		return err
	}
	items, err := collectPacked([]string{ch.Source}, 0)
	if err != nil {
		return err
	}
	rootName := items[0].rec.name
	for _, it := range items {
		name := target + strings.TrimPrefix(it.rec.name, rootName)
		if err := validName(name); err != nil {
			return err
		}
		if _, ok := b.entries[name]; ok {
			return errfmt.Errorf("%w: %s", fs.ErrExist, name)
		}
	}
	for _, it := range items {
		name := target + strings.TrimPrefix(it.rec.name, rootName)
		e := &updEntry{rec: it.rec}
		e.rec.name = name
		if !e.rec.isDir {
			refs, total, serr := b.stageFile(it.disk)
			if serr != nil {
				return serr
			}
			e.refs = refs
			e.rec.size = total
			e.rec.firstChunk = 0
			e.rec.chunkCount = uint32(len(refs))
		}
		b.entries[name] = e
	}
	return nil
}

func (b *updBuilder) applyReplace(ch Change) error {
	if err := validName(ch.Path); err != nil {
		return err
	}
	old, ok := b.entries[ch.Path]
	if !ok {
		return errfmt.Errorf("%w: %s", ErrNotFound, ch.Path)
	}
	if old.rec.isDir {
		return errfmt.Errorf("faw5: cannot replace directory %s", ch.Path)
	}
	if ch.Source == "" {
		return errfmt.Errorf("faw5: replace source is empty")
	}
	info, err := os.Lstat(ch.Source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errfmt.Errorf("faw5: replace source is not a regular file")
	}
	refs, total, err := b.stageFile(ch.Source)
	if err != nil {
		return err
	}
	rec := statToRec(ch.Source, ch.Path, info, false)
	rec.size = total
	rec.chunkCount = uint32(len(refs))
	rec.firstChunk = 0
	old.rec = rec
	old.refs = refs
	return nil
}

func (b *updBuilder) applyDelete(ch Change) error {
	if _, ok := b.entries[ch.Path]; !ok {
		return errfmt.Errorf("%w: %s", ErrNotFound, ch.Path)
	}
	del := make([]string, 0, 4)
	prefix := ch.Path + "/"
	for name := range b.entries {
		if name == ch.Path || strings.HasPrefix(name, prefix) {
			del = append(del, name)
		}
	}
	for _, name := range del {
		delete(b.entries, name)
	}
	return nil
}

func (b *updBuilder) applyRename(ch Change) error {
	old, ok := b.entries[ch.Path]
	if !ok {
		return errfmt.Errorf("%w: %s", ErrNotFound, ch.Path)
	}
	if err := validName(ch.NewName); err != nil {
		return err
	}
	if old.rec.isDir && strings.HasPrefix(ch.NewName, ch.Path+"/") {
		return errfmt.Errorf("faw5: cannot rename directory into itself")
	}
	oldPrefix := ch.Path + "/"
	move := make(map[string]string)
	for name := range b.entries {
		if name == ch.Path {
			move[name] = ch.NewName
		} else if old.rec.isDir && strings.HasPrefix(name, oldPrefix) {
			move[name] = ch.NewName + strings.TrimPrefix(name, ch.Path)
		}
	}
	for src, dst := range move {
		if dst != src {
			if _, exists := b.entries[dst]; exists {
				if _, also := move[dst]; !also {
					return errfmt.Errorf("%w: %s", fs.ErrExist, dst)
				}
			}
		}
	}
	seen := make(map[string]bool, len(move))
	for _, dst := range move {
		if seen[dst] {
			return errfmt.Errorf("%w: %s", fs.ErrExist, dst)
		}
		seen[dst] = true
	}
	for src, dst := range move {
		e := b.entries[src]
		delete(b.entries, src)
		e.rec.name = dst
		b.entries[dst] = e
	}
	return nil
}

func (b *updBuilder) validateTree() error {
	names := make([]string, 0, len(b.entries))
	for name := range b.entries {
		if err := validName(name); err != nil {
			return err
		}
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		parts := strings.Split(name, "/")
		for i := 1; i < len(parts); i++ {
			anc := strings.Join(parts[:i], "/")
			if ae, ok := b.entries[anc]; ok && !ae.rec.isDir {
				return errfmt.Errorf("%w: path %s is below file %s", fs.ErrExist, name, anc)
			}
		}
		if !b.entries[name].rec.isDir {
			prefix := name + "/"
			idx := sort.SearchStrings(names, prefix)
			if idx < len(names) && strings.HasPrefix(names[idx], prefix) {
				return errfmt.Errorf("%w: file %s has descendants", fs.ErrExist, name)
			}
		}
	}
	return nil
}
