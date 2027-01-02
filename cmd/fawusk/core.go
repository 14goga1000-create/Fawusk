package main

import (
	"archive/zip"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"engine/v2/zipfast"
)

const appVersion = "1.6"
const maxDirectory = uint64(64) << 20

type item struct {
	path, name string
	info       os.FileInfo
}

func check(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}
func isLink(info os.FileInfo) bool {
	return info.Mode()&(os.ModeSymlink|os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0
}

// Portable paths deliberately reject Windows aliases and ambiguous names.
func safeName(name string) (string, error) {
	if !utf8.ValidString(name) || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") {
		return "", errors.New(tr("Недопустимый путь в архиве"))
	}
	if len(name) > 3000 {
		return "", errors.New(tr("Слишком длинный путь в архиве (максимум 3000 байт)"))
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

func plan(ctx context.Context, inputs []string, output string) ([]item, int64, error) {
	if len(inputs) == 0 {
		return nil, 0, errors.New(tr("Добавьте файлы или папку"))
	}
	out, _ := filepath.Abs(output)
	outLen := len(out)
	seen := map[string]bool{}
	roots := map[string]bool{}
	entries := make([]item, 0, 256)
	var total int64
	for _, p := range inputs {
		abs, e := filepath.Abs(p)
		if e != nil {
			return nil, 0, e
		}
		key := strings.ToLower(abs)
		if roots[key] {
			continue
		}
		roots[key] = true
		root := filepath.Base(abs)
		if root == "." || root == string(filepath.Separator) {
			return nil, 0, errors.New(tr("Выберите папку, а не корень диска"))
		}
		var visit func(path, rel string, info os.FileInfo) error
		visit = func(path, rel string, info os.FileInfo) error {
			if e := check(ctx); e != nil {
				return e
			}
			if len(path) == outLen && strings.EqualFold(path, out) {
				return errors.New(tr("Архив нельзя создавать внутри выбранной папки или поверх исходного файла"))
			}
			if isLink(info) || platformUnsafe(path, info) {
				return fmt.Errorf(tr("Ссылки, junction и специальные файлы не поддерживаются: %s"), path)
			}
			if !info.IsDir() && !info.Mode().IsRegular() {
				return fmt.Errorf(tr("Необычный тип файла: %s"), path)
			}
			name := root
			if rel != "." {
				name += "/" + filepath.ToSlash(rel)
			}
			clean, e := safeName(name)
			if e != nil {
				return e
			}
			key := strings.ToLower(clean)
			if seen[key] {
				return fmt.Errorf(tr("Совпадающие имена в архиве: %s"), name)
			}
			seen[key] = true
			if len(entries) >= maxFiles {
				return errors.New(tr("Лимит: 100 000 элементов"))
			}
			if !info.IsDir() {
				if uint64(info.Size()) > maxSingle {
					return errors.New(tr("Лимит: 8 ГиБ на один файл"))
				}
				total += info.Size()
				if uint64(total) > maxTotal {
					return errors.New(tr("Лимит: 20 ГиБ исходных данных"))
				}
			}
			if info.IsDir() {
				name += "/"
			}
			entries = append(entries, item{path, name, info})
			return nil
		}
		info, e := os.Lstat(abs)
		if e != nil {
			if pathTooLongHint(abs) {
				return nil, 0, fmt.Errorf(tr("Слишком длинный путь: %s: %v"), abs, e)
			}
			return nil, 0, fmt.Errorf("%s: %w", abs, e)
		}
		if e = visit(abs, ".", info); e != nil {
			return nil, 0, e
		}
		if info.IsDir() {
			if runtime.GOOS == "windows" {
				var walkDir func(dirPath, relDir string) error
				walkDir = func(dirPath, relDir string) error {
					list, e := readDirBounded(dirPath, maxFiles)
					if e != nil {
						if pathTooLongHint(dirPath) {
							return fmt.Errorf(tr("Слишком длинный путь: %s: %v"), dirPath, e)
						}
						return fmt.Errorf("%s: %w", dirPath, e)
					}
					infos := make([]os.FileInfo, len(list))
					ierrs := make([]error, len(list))
					if e := forEachDirEntry(ctx, list, nil, func(i int, d fs.DirEntry) {
						infos[i], ierrs[i] = d.Info()
					}); e != nil {
						return e
					}
					for i, d := range list {
						child := filepath.Join(dirPath, d.Name())
						if ierrs[i] != nil {
							return fmt.Errorf("%s: %w", child, ierrs[i])
						}
						rel := d.Name()
						if relDir != "" {
							rel = relDir + string(filepath.Separator) + d.Name()
						}
						if e := visit(child, rel, infos[i]); e != nil {
							return e
						}
						if infos[i].IsDir() {
							if e := walkDir(child, rel); e != nil {
								return e
							}
						}
					}
					return nil
				}
				if e = walkDir(abs, ""); e != nil {
					return nil, 0, e
				}
			} else {
				e = filepath.Walk(abs, func(path string, info os.FileInfo, err error) error {
					if err != nil {
						if pathTooLongHint(path) {
							return fmt.Errorf(tr("Слишком длинный путь: %s: %v"), path, err)
						}
						return fmt.Errorf("%s: %w", path, err)
					}
					if path == abs {
						return nil
					}
					rel := "."
					if len(path) > len(abs) && path[len(abs)] == os.PathSeparator && strings.HasPrefix(path, abs) {
						rel = path[len(abs)+1:]
					} else {
						var rerr error
						rel, rerr = filepath.Rel(abs, path)
						if rerr != nil {
							return rerr
						}
					}
					return visit(path, rel, info)
				})
				if e != nil {
					return nil, 0, e
				}
			}
		}
		if st, e := os.Stat(abs); e == nil && st.IsDir() {
			rel, e := filepath.Rel(abs, out)
			if e == nil && (rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")) {
				return nil, 0, errors.New(tr("Сохраните архив вне выбранной папки"))
			}
		}
	}
	return entries, total, nil
}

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
func pack(ctx context.Context, inputs []string, output, format string, level int, progress report) (err error) {
	if format == "faw5" {
		return packFAW5(ctx, inputs, output, level, progress)
	}
	if format == "faw" || format == "faw4" || format == "faw4-zstd" || format == "faw4-lzma2" {
		if format == "faw4-zstd" || format == "faw4-lzma2" {
			o := faw4OptionsFrom(ctx)
			if strings.TrimSpace(o.Codec) == "" {
				if format == "faw4-zstd" {
					o.Codec = "zstd"
				} else {
					o.Codec = "lzma2"
				}
				ctx = withFAW4Options(ctx, o)
			}
		}
		return packFAW4(ctx, inputs, output, level, progress)
	}
	if format == "faw3" {
		return packFAW3(ctx, inputs, output, level, progress)
	}
	if format == "faw2" {
		return packFAW2(ctx, inputs, output, level, progress)
	}
	if format == "faw1" {
		format = "faw"
	}
	return packLegacy(ctx, inputs, output, format, level, progress)
}

func packLegacy(ctx context.Context, inputs []string, output, format string, level int, progress report) (err error) {
	if progress == nil {
		progress = func(int, string) {}
	}
	if format != "zip" && format != "faw" {
		return errors.New(tr("Создание RAR не поддерживается: нужен лицензированный RAR. Выберите ZIP или FAW"))
	}
	if !strings.EqualFold(filepath.Ext(output), "."+format) {
		return fmt.Errorf(tr("Имя архива должно заканчиваться на .%s"), format)
	}
	if _, e := os.Lstat(output); e == nil {
		return errors.New(tr("Файл назначения уже существует; выберите другое имя"))
	} else if !os.IsNotExist(e) {
		return e
	}
	progress(0, tr("Проверка исходных файлов…"))
	entries, total, e := plan(ctx, inputs, output)
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(output), ".fawusk-*.tmp")
	if e != nil {
		return e
	}
	tmpName := tmp.Name()
	defer func() { tmp.Close(); os.Remove(tmpName) }()
	offset := int64(0)
	if format == "faw" {
		offset = 32
		if _, e = tmp.Write(make([]byte, 32)); e != nil {
			return e
		}
	}
	zw := zip.NewWriter(tmp)
	zw.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, level) })
	counter := &copying{ctx: ctx, total: total, report: progress}
	emitWorkProgress(ctx, "pack", 0, total)
	buffer := make([]byte, 128*1024)
	for _, it := range entries {
		if e = check(ctx); e != nil {
			zw.Close()
			return e
		}
		h, e := zip.FileInfoHeader(it.info)
		if e != nil {
			zw.Close()
			return e
		}
		h.Name = it.name
		h.Method = zip.Deflate
		h.NonUTF8 = false
		h.SetMode(it.info.Mode().Perm())
		if it.info.IsDir() {
			h.Method = zip.Store
			h.SetMode(os.ModeDir | 0755)
		}
		w, e := zw.CreateHeader(h)
		if e != nil {
			zw.Close()
			return e
		}
		if it.info.IsDir() {
			continue
		}
		f, e := os.Open(it.path)
		if e != nil {
			zw.Close()
			return e
		}
		st, e := f.Stat()
		if e != nil || !st.Mode().IsRegular() || st.Size() != it.info.Size() || !st.ModTime().Equal(it.info.ModTime()) || !os.SameFile(st, it.info) {
			f.Close()
			zw.Close()
			return errors.New(tr("Исходный файл изменился во время упаковки"))
		}
		counter.label = tr("Упаковка: ") + it.name
		n, e := io.CopyBuffer(io.MultiWriter(w, counter), io.LimitReader(f, it.info.Size()+1), buffer)
		after, se := f.Stat()
		f.Close()
		if e != nil {
			zw.Close()
			return e
		}
		if se != nil || n != it.info.Size() || !after.ModTime().Equal(st.ModTime()) {
			zw.Close()
			return errors.New(tr("Исходный файл изменился во время упаковки"))
		}
	}
	if e = zw.Close(); e != nil {
		return e
	}
	if format == "faw" {
		end, e := tmp.Seek(0, io.SeekCurrent)
		if e != nil {
			return e
		}
		payload := uint64(end - offset)
		header := make([]byte, 32)
		copy(header, fawMagic[:])
		binary.LittleEndian.PutUint16(header[8:10], 1)
		binary.LittleEndian.PutUint64(header[16:24], payload)
		binary.LittleEndian.PutUint32(header[24:28], crc32.ChecksumIEEE(header[:24]))
		if _, e = tmp.WriteAt(header, 0); e != nil {
			return e
		}
		progress(99, tr("Проверка целостности FAW…"))
		hash := sha256.New()
		c := &copying{ctx: ctx, total: int64(payload), report: func(int, string) {}}
		if _, e = io.CopyBuffer(io.MultiWriter(hash, c), io.NewSectionReader(tmp, 32, int64(payload)), make([]byte, 128*1024)); e != nil {
			return e
		}
		if _, e = tmp.Write(hash.Sum(nil)); e != nil {
			return e
		}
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

// Bound central-directory allocation before archive/zip parses untrusted data.
func inspectDirectory(r io.ReaderAt, size int64) error {
	if size < 22 {
		return errors.New(tr("Слишком короткий ZIP"))
	}
	n := int64(65557)
	if size < n {
		n = size
	}
	tail := make([]byte, n)
	if _, e := r.ReadAt(tail, size-n); e != nil {
		return e
	}
	pos := -1
	for i := len(tail) - 22; i >= 0; i-- {
		if binary.LittleEndian.Uint32(tail[i:i+4]) == 0x06054b50 && i+22+int(binary.LittleEndian.Uint16(tail[i+20:i+22])) == len(tail) {
			pos = i
			break
		}
	}
	if pos < 0 {
		return errors.New(tr("Повреждено окончание ZIP"))
	}
	b := tail[pos:]
	if binary.LittleEndian.Uint16(b[4:6]) != 0 || binary.LittleEndian.Uint16(b[6:8]) != 0 {
		return errors.New(tr("Многотомные архивы не поддерживаются"))
	}
	count := uint64(binary.LittleEndian.Uint16(b[10:12]))
	length := uint64(binary.LittleEndian.Uint32(b[12:16]))
	off := uint64(binary.LittleEndian.Uint32(b[16:20]))
	eocd := size - n + int64(pos)
	if count == 65535 || length == 0xffffffff || off == 0xffffffff {
		if eocd < 20 {
			return errors.New(tr("Повреждён ZIP64"))
		}
		loc := make([]byte, 20)
		if _, e := r.ReadAt(loc, eocd-20); e != nil {
			return e
		}
		if binary.LittleEndian.Uint32(loc[:4]) != 0x07064b50 || binary.LittleEndian.Uint32(loc[4:8]) != 0 || binary.LittleEndian.Uint32(loc[16:20]) != 1 {
			return errors.New(tr("Неподдерживаемый ZIP64"))
		}
		zoff := binary.LittleEndian.Uint64(loc[8:16])
		if size < 56 || zoff > uint64(size-56) {
			return errors.New(tr("Неверный адрес ZIP64"))
		}
		z := make([]byte, 56)
		if _, e := r.ReadAt(z, int64(zoff)); e != nil {
			return e
		}
		if binary.LittleEndian.Uint32(z[:4]) != 0x06064b50 || binary.LittleEndian.Uint32(z[16:20]) != 0 || binary.LittleEndian.Uint32(z[20:24]) != 0 {
			return errors.New(tr("Неподдерживаемый ZIP64"))
		}
		count = binary.LittleEndian.Uint64(z[32:40])
		length = binary.LittleEndian.Uint64(z[40:48])
		off = binary.LittleEndian.Uint64(z[48:56])
	}
	if count > maxFiles || length > maxDirectory || off > uint64(size) || length > uint64(size)-off {
		return errors.New(tr("Превышен лимит или повреждён каталог ZIP"))
	}
	return nil
}
func archive(ctx context.Context, path string, progress report) (*os.File, *zip.Reader, *zipfast.Reader, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, nil, nil, e
	}
	fail := func(e error) (*os.File, *zip.Reader, *zipfast.Reader, error) { f.Close(); return nil, nil, nil, e }
	st, e := f.Stat()
	if e != nil {
		return fail(e)
	}
	size := st.Size()
	if !st.Mode().IsRegular() || size > int64(maxTotal)+(1<<30) {
		return fail(errors.New(tr("Слишком большой или неподдерживаемый файл")))
	}
	var reader io.ReaderAt = f
	var magic [8]byte
	f.ReadAt(magic[:], 0)
	if magic == fawMagic {
		h := make([]byte, 32)
		if _, e = f.ReadAt(h, 0); e != nil {
			return fail(e)
		}
		if binary.LittleEndian.Uint16(h[8:10]) != 1 || binary.LittleEndian.Uint16(h[10:12]) != 0 || binary.LittleEndian.Uint32(h[12:16]) != 0 || binary.LittleEndian.Uint32(h[28:32]) != 0 || crc32.ChecksumIEEE(h[:24]) != binary.LittleEndian.Uint32(h[24:28]) {
			return fail(errors.New(tr("Повреждён заголовок или неподдерживаемая версия FAW")))
		}
		length := binary.LittleEndian.Uint64(h[16:24])
		if size < 64 || length != uint64(size-64) {
			return fail(errors.New(tr("Неверный размер FAW")))
		}
		progress(0, tr("Проверка SHA-256…"))
		hash := sha256.New()
		c := &copying{ctx: ctx, total: int64(length), report: func(int, string) {}}
		if _, e = io.CopyBuffer(io.MultiWriter(hash, c), io.NewSectionReader(f, 32, int64(length)), make([]byte, 128*1024)); e != nil {
			return fail(e)
		}
		stored := make([]byte, 32)
		if _, e = f.ReadAt(stored, 32+int64(length)); e != nil {
			return fail(e)
		}
		if !equalBytes(stored, hash.Sum(nil)) {
			return fail(errors.New(tr("FAW повреждён: SHA-256 не совпадает")))
		}
		reader = io.NewSectionReader(f, 32, int64(length))
		size = int64(length)
	} else if strings.EqualFold(filepath.Ext(path), ".faw") {
		return fail(errors.New(tr("Этот файл не является архивом FAW")))
	}
	if e = inspectDirectory(reader, size); e != nil {
		return fail(e)
	}
	zr, ze := zip.NewReader(reader, size)
	if ze != nil && !(ze == zip.ErrInsecurePath && zr != nil) {
		zr = nil
	}
	if zr != nil {
		encrypted := false
		for _, zf := range zr.File {
			if zf.Flags&0x41 != 0 || zf.Method == 99 {
				encrypted = true
				break
			}
		}
		if !encrypted {
			registerZipCodecs(zr)
			return f, zr, nil, nil
		}
		if faw4OptionsFrom(ctx).Password == "" {
			return fail(zipfast.ErrEncrypted)
		}
	}
	zf, ze := zipfast.OpenReaderAtPassword(reader, size, faw4OptionsFrom(ctx).Password)
	if ze != nil {
		return fail(ze)
	}
	return f, nil, zf, nil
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
func unpack(ctx context.Context, path, dest string, progress report) (err error) {
	f, e := os.Open(faw4FirstInputFile(path))
	if e != nil {
		return e
	}
	var prefix [10]byte
	_, e = f.ReadAt(prefix[:], 0)
	f.Close()
	if e == nil && equalBytes(prefix[:8], fawMagic[:]) {
		if prefix[8] == 5 {
			return walkFAW5(ctx, path, dest, progress, nil)
		}
		switch binary.LittleEndian.Uint16(prefix[8:10]) {
		case 2:
			return unpackFAW2(ctx, path, dest, progress)
		case 3:
			return unpackFAW3(ctx, path, dest, progress)
		case 4:
			return walkFAW4(ctx, path, dest, progress, nil)
		}
	}
	if v, ve := archiveVersion(path); ve == nil && supportedExternal(v) {
		return walkExternal(ctx, path, v, dest, progress, nil, false)
	}
	return unpackLegacy(ctx, path, dest, progress)
}

func unpackLegacy(ctx context.Context, path, dest string, progress report) error {
	return walkLegacy(ctx, path, dest, progress, nil)
}
func walkLegacy(ctx context.Context, path, dest string, progress report, visit entryVisitor) (err error) {
	if progress == nil {
		progress = func(int, string) {}
	}
	f, zr, zf, e := archive(ctx, path, progress)
	if e != nil {
		return e
	}
	defer f.Close()
	records, total, e := zipRecords(ctx, zr, zf)
	if e != nil {
		return e
	}
	if avFromContext(ctx) != nil {
		meta := make([]archiveEntry, 0, len(records))
		for _, r := range records {
			meta = append(meta, r.entry)
		}
		if e := validateEditionMetadata(meta); e != nil {
			return e
		}
	}
	selected := selectedName(ctx)
	if selected != "" {
		found := false
		for _, r := range records {
			if r.entry.Name == selected && !r.entry.Directory {
				found = true
				if r.entry.Size > previewLimit {
					return errors.New(tr("Просмотр ограничен 1 ГиБ"))
				}
			}
		}
		if !found {
			return errors.New(tr("Файл отсутствует в ZIP"))
		}
	}
	sink, e := newExtractionSink(ctx, dest)
	if e != nil {
		return e
	}
	sink.selected = selectedName(ctx)
	defer sink.cleanup()
	counter := &copying{ctx: ctx, total: int64(total), report: progress}
	emitWorkProgress(ctx, "read", 0, int64(total))
	buffer := make([]byte, 128*1024)
	for _, record := range records {
		z := record
		meta := record.entry
		if selected != "" && meta.Name != selected {
			continue
		}
		if e = check(ctx); e != nil {
			return e
		}
		name := meta.Name
		if visit != nil {
			visit(meta)
		}
		if meta.Directory {
			if e = sink.directory(name); e != nil {
				return e
			}
			if meta.DateKnown {
				sink.directoryTimestamp(name, z.modified)
			}
			continue
		}
		r, e := z.open()
		if e != nil {
			return e
		}
		w, e := sink.file(name)
		if e != nil {
			r.Close()
			return e
		}
		counter.label = tr("Распаковка: ") + z.name
		n, e := io.CopyBuffer(io.MultiWriter(w, counter), io.LimitReader(r, int64(z.size)+1), buffer)
		ce := w.Close()
		r.Close()
		if e != nil {
			return fmt.Errorf("%s: %w", z.name, e)
		}
		if ce != nil {
			return ce
		}
		if uint64(n) != z.size {
			return errors.New(tr("Размер файла не совпадает с каталогом архива"))
		}
		if !z.modified.IsZero() {
			sink.timestamp(name, z.modified)
		}
	}
	if e = check(ctx); e != nil {
		return e
	}
	if e = sink.publish(ctx); e != nil {
		return e
	}
	progress(100, tr("Готово: ")+dest)
	return nil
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
