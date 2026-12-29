package main

// Root bridge for the FAW 5 format (engine/v2/faw5). FAW 5 stores files as
// content-defined, deduplicated chunks and keeps FAW 1-4 archives readable.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"engine/v2/faw5"
)

type faw5OptionsKey struct{}

type faw5Settings struct {
	password        string
	codec           faw5.Codec
	recoveryPercent int
	volumeMB        int
}

type faw5Stats = faw5.Stats

func withFAW5Settings(ctx context.Context, s faw5Settings) context.Context {
	return context.WithValue(ctx, faw5OptionsKey{}, s)
}

func withFAW5Password(ctx context.Context, password string) context.Context {
	s, _ := ctx.Value(faw5OptionsKey{}).(faw5Settings)
	s.password = password
	return withFAW5Settings(ctx, s)
}

func withFAW5Reliability(ctx context.Context, recoveryPercent, volumeMB int) context.Context {
	s, _ := ctx.Value(faw5OptionsKey{}).(faw5Settings)
	s.recoveryPercent = recoveryPercent
	s.volumeMB = volumeMB
	return withFAW5Settings(ctx, s)
}

func withFAW5PackOptions(ctx context.Context, password string, recoveryPercent, volumeMB int) context.Context {
	s, _ := ctx.Value(faw5OptionsKey{}).(faw5Settings)
	s.password = password
	s.recoveryPercent = recoveryPercent
	s.volumeMB = volumeMB
	return withFAW5Settings(ctx, s)
}

func withFAW5Codec(ctx context.Context, codec string) context.Context {
	s, _ := ctx.Value(faw5OptionsKey{}).(faw5Settings)
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "fe1":
		s.codec = faw5.CodecFE1
	case "zstd":
		s.codec = faw5.CodecZstd
	case "store":
		s.codec = faw5.CodecStore
	default:
		s.codec = faw5.CodecAuto
	}
	return withFAW5Settings(ctx, s)
}

func faw5SettingsFrom(ctx context.Context) faw5Settings {
	s, _ := ctx.Value(faw5OptionsKey{}).(faw5Settings)
	return s
}

func faw5Error(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, faw5.ErrPasswordRequired):
		return errArchivePasswordRequired
	case errors.Is(err, faw5.ErrPasswordWrong):
		return errWrongArchivePassword
	case errors.Is(err, faw5.ErrNotFound):
		return errors.New(tr("Файл отсутствует в архиве"))
	default:
		return err
	}
}

func openFAW5(ctx context.Context, p string) (*faw5.Archive, error) {
	if err := check(ctx); err != nil {
		return nil, err
	}
	password := faw5SettingsFrom(ctx).password
	arc, err := faw5.Open(faw4FirstInputFile(p), faw5.OpenOptions{Password: []byte(password)})
	if err != nil {
		return nil, faw5Error(err)
	}
	return arc, nil
}

func faw5ArchiveStats(ctx context.Context, p string) (faw5Stats, error) {
	arc, err := openFAW5(ctx, p)
	if err != nil {
		return faw5Stats{}, err
	}
	defer arc.Close()
	return arc.Stats(), nil
}

func faw5ArchiveNeedsPassword(p string) bool {
	f, e := os.Open(faw4FirstInputFile(p))
	if e != nil {
		return false
	}
	defer f.Close()
	var head [10]byte
	if _, e = io.ReadFull(f, head[:]); e != nil {
		return false
	}
	if string(head[:8]) != string(fawMagic[:]) || head[8] != 5 {
		return false
	}
	return head[9]&1 != 0
}

func packFAW5(ctx context.Context, inputs []string, output string, level int, progress report) (err error) {
	if progress == nil {
		progress = func(int, string) {}
	}
	if !strings.EqualFold(filepath.Ext(output), ".faw") {
		return errors.New(tr("Имя архива должно заканчиваться на .faw"))
	}
	if _, e := os.Lstat(output); e == nil {
		return errors.New(tr("Файл назначения уже существует; выберите другое имя"))
	} else if !os.IsNotExist(e) {
		return e
	}
	progress(0, tr("Проверка исходных файлов…"))
	if _, _, e := plan(ctx, inputs, output); e != nil {
		return e
	}
	opts := faw5.DefaultOptions()
	switch level {
	case 1:
		opts.Level = faw5.LevelFast
	case 9:
		opts.Level = faw5.LevelBest
	default:
		opts.Level = faw5.LevelBalanced
	}
	settings := faw5SettingsFrom(ctx)
	opts.Codec = settings.codec
	if settings.password != "" {
		opts.Password = []byte(settings.password)
	}
	opts.RecoveryPercent = settings.recoveryPercent
	if settings.volumeMB > 0 {
		if e := faw5VolumeConflict(output); e != nil {
			return e
		}
		opts.VolumeSize = uint64(settings.volumeMB) << 20
		return packFAW5Volumes(ctx, inputs, output, opts, progress)
	}
	tmp, e := os.CreateTemp(filepath.Dir(output), ".fawusk-*.tmp")
	if e != nil {
		return e
	}
	tmpName := tmp.Name()
	defer func() { tmp.Close(); os.Remove(tmpName) }()
	progress(5, tr("Упаковка FAW 5…"))
	emitWorkProgress(ctx, "pack", 0, 0)
	if _, e = faw5.Pack(tmp, inputs, opts); e != nil {
		return faw5Error(e)
	}
	if e = check(ctx); e != nil {
		return e
	}
	if e = tmp.Sync(); e != nil {
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}
	emitWorkProgress(ctx, "save", 0, 0)
	if e = beforeArchivePublish(ctx, tmpName); e != nil {
		return e
	}
	emitWorkProgress(ctx, "save", 0, 0)
	if e = publishFile(tmpName, output); e != nil {
		return e
	}
	progress(100, tr("Готово: ")+output)
	return nil
}

func faw5VolumeConflict(output string) error {
	if _, e := os.Lstat(output); e == nil {
		return errors.New(tr("Файл назначения уже существует; выберите другое имя"))
	} else if !os.IsNotExist(e) {
		return e
	}
	if faw5.VolumeCount(output) > 0 {
		return errors.New(tr("Файл назначения уже существует; выберите другое имя"))
	}
	return nil
}

func packFAW5Volumes(ctx context.Context, inputs []string, output string, opts faw5.Options, progress report) (err error) {
	dir := filepath.Dir(output)
	probe, e := os.CreateTemp(dir, ".fawusk-vol-*.tmp")
	if e != nil {
		return e
	}
	tmpBase := probe.Name()
	if e = probe.Close(); e != nil {
		os.Remove(tmpBase)
		return e
	}
	if e = os.Remove(tmpBase); e != nil {
		return e
	}
	parts := []string(nil)
	defer func() {
		for _, p := range parts {
			os.Remove(p)
		}
	}()
	progress(5, tr("Упаковка FAW 5…"))
	emitWorkProgress(ctx, "pack", 0, 0)
	if _, parts, e = faw5.PackVolumes(tmpBase, inputs, opts); e != nil {
		parts = nil
		return faw5Error(e)
	}
	if len(parts) == 0 {
		return errors.New(tr("Не удалось создать тома архива"))
	}
	if e = check(ctx); e != nil {
		return e
	}
	emitWorkProgress(ctx, "save", 0, 0)
	if e = beforeArchivePublish(ctx, parts[0]); e != nil {
		return e
	}
	emitWorkProgress(ctx, "save", 0, 0)
	finalParts := faw5.VolumePaths(output, len(parts))
	published := make([]string, 0, len(finalParts))
	for i := range parts {
		if e = check(ctx); e != nil {
			for _, f := range published {
				os.Remove(f)
			}
			return e
		}
		if e = publishFile(parts[i], finalParts[i]); e != nil {
			for _, f := range published {
				os.Remove(f)
			}
			return e
		}
		published = append(published, finalParts[i])
	}
	progress(100, tr("Готово: ")+output)
	return nil
}

func verifyFAW5(ctx context.Context, p string, progress report) (files int, total uint64, err error) {
	if progress == nil {
		progress = func(int, string) {}
	}
	arc, err := openFAW5(ctx, p)
	if err != nil {
		return 0, 0, err
	}
	defer arc.Close()
	progress(0, tr("Проверка FAW 5…"))
	if err := faw5Error(arc.Verify()); err != nil {
		return 0, 0, err
	}
	entries := arc.Entries()
	buffer := make([]byte, 128*1024)
	for _, e := range entries {
		if e.IsDir {
			continue
		}
		if err := check(ctx); err != nil {
			return 0, 0, err
		}
		r, err := arc.Open(e.Name)
		if err != nil {
			return 0, 0, faw5Error(err)
		}
		var size uint64
		for {
			if err := check(ctx); err != nil {
				r.Close()
				return 0, 0, err
			}
			n, readErr := r.Read(buffer)
			if n > 0 {
				size += uint64(n)
				if size > maxSingle {
					r.Close()
					return 0, 0, errors.New(tr("Лимит alpha: 8 ГиБ на один файл"))
				}
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				r.Close()
				return 0, 0, faw5Error(readErr)
			}
		}
		if err := r.Close(); err != nil {
			return 0, 0, err
		}
		if size != e.Size {
			return 0, 0, errors.New(tr("Размер файла не совпадает с каталогом архива"))
		}
		files++
		total += size
	}
	progress(100, tr("Готово: ")+p)
	return files, total, nil
}

func walkFAW5(ctx context.Context, p, dest string, progress report, visit entryVisitor) error {
	if progress == nil {
		progress = func(int, string) {}
	}
	if err := check(ctx); err != nil {
		return err
	}
	arc, err := openFAW5(ctx, p)
	if err != nil {
		return err
	}
	defer arc.Close()
	limits := extractLimitsFrom(ctx)
	raw := arc.Entries()
	if len(raw) > limits.MaxFiles {
		return limits.filesError()
	}
	guard := newNameGuard()
	entries := make([]archiveEntry, 0, len(raw))
	var total uint64
	for _, fe := range raw {
		name := strings.TrimSuffix(fe.Name, "/")
		if name == "" {
			return errors.New(tr("Пустой путь в архиве"))
		}
		if err := limits.checkDepth(name); err != nil {
			return err
		}
		if err := guard.validate(name, fe.IsDir); err != nil {
			return err
		}
		var size uint64
		if !fe.IsDir {
			size = fe.Size
			if size > limits.MaxEntryBytes || size > limits.MaxTotalBytes-total {
				return limits.sizeError()
			}
			total += size
		}
		modified := int64(0)
		dateKnown := false
		if !fe.Modified.IsZero() {
			modified = fe.Modified.Unix()
			dateKnown = modified != 0
		}
		entries = append(entries, archiveEntry{
			Name:      name,
			Size:      size,
			Directory: fe.IsDir,
			SizeKnown: !fe.IsDir,
			Modified:  modified,
			DateKnown: dateKnown,
			Mode:      uint32(fe.Mode.Perm()),
		})
	}
	avActive := avFromContext(ctx) != nil
	factoryActive := entryFactory(ctx) != nil
	if avActive || factoryActive {
		if err := validateEditionMetadata(entries); err != nil {
			return err
		}
	}
	if visit != nil {
		for _, meta := range entries {
			visit(meta)
		}
	}
	selected := selectedName(ctx)
	if selected != "" {
		found := false
		for _, meta := range entries {
			if meta.Name == selected && !meta.Directory {
				found = true
				if meta.Size > previewLimit {
					return errors.New(tr("Просмотр ограничен 1 ГиБ"))
				}
			}
		}
		if !found {
			return errors.New(tr("Файл отсутствует в архиве"))
		}
	}
	if dest == "" && !avActive && !factoryActive {
		return nil
	}
	sink, err := newExtractionSink(ctx, dest)
	if err != nil {
		return err
	}
	defer sink.cleanup()
	sink.selected = selected
	counter := &copying{ctx: ctx, total: int64(total), report: progress}
	emitWorkProgress(ctx, "read", 0, int64(total))
	buffer := make([]byte, 128*1024)
	for _, meta := range entries {
		if err := check(ctx); err != nil {
			return err
		}
		if selected != "" && meta.Name != selected {
			continue
		}
		if meta.Directory {
			if err := sink.directory(meta.Name); err != nil {
				return err
			}
			if meta.DateKnown {
				sink.directoryTimestamp(meta.Name, time.Unix(meta.Modified, 0))
			}
			continue
		}
		r, err := arc.Open(meta.Name)
		if err != nil {
			return fmt.Errorf("%s: %w", meta.Name, faw5Error(err))
		}
		w, err := sink.file(meta.Name)
		if err != nil {
			r.Close()
			return err
		}
		counter.label = tr("Распаковка: ") + meta.Name
		n, copyErr := io.CopyBuffer(io.MultiWriter(w, counter), io.LimitReader(r, int64(meta.Size)+1), buffer)
		closeErr := w.Close()
		readErr := r.Close()
		if copyErr != nil {
			return fmt.Errorf("%s: %w", meta.Name, copyErr)
		}
		if closeErr != nil {
			return closeErr
		}
		if readErr != nil {
			return readErr
		}
		if uint64(n) != meta.Size {
			return errors.New(tr("Размер файла не совпадает с каталогом архива"))
		}
		if meta.DateKnown {
			sink.timestamp(meta.Name, time.Unix(meta.Modified, 0))
		}
	}
	if err := check(ctx); err != nil {
		return err
	}
	if err := sink.publish(ctx); err != nil {
		return err
	}
	progress(100, tr("Готово: ")+dest)
	return nil
}
