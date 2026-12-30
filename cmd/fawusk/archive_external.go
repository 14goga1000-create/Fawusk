package main

// Native readers for external archive formats (RAR, 7z, ISO, TAR and
// gzip/bzip2/xz/zstd streams). No external program (WinRAR, 7-Zip, etc.) is
// started: every format is parsed in-process. Entries are validated by the
// same name/limit rules as ZIP and FAW and fed to the common extraction sink
// (which also feeds CustomAV when scanning).
import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// FAW versions stay 1..3 and ZIP keeps -1 for compatibility with older code.
const (
	archiveZIP = -1
	archiveRAR = -2
	archive7z  = -3
	archiveISO = -4
	archiveTAR = -5
	archiveGZ  = -6
	archiveBZ2 = -7
	archiveXZ  = -8
	archiveZST = -9
)

// externalReader is a sequential cursor over an external archive.
// Next advances to the next entry; io.EOF means the archive ended. Open returns
// the content of the current entry and is only called after Next.
type externalReader interface {
	Next() (archiveEntry, error)
	Open() (io.ReadCloser, error)
	// Random reports that skipping the current entry is free (no decoding).
	Random() bool
	Close() error
}

func supportedExternal(kind int) bool { return kind <= archiveRAR && kind >= archiveZST }

// archiveFormatName returns the container name stored in CustomAV reports.
func archiveFormatName(p string) string {
	v, _ := archiveVersion(p)
	switch v {
	case archiveRAR:
		return "rar"
	case archive7z:
		return "7z"
	case archiveISO:
		return "iso"
	case archiveTAR:
		return "tar"
	case archiveGZ:
		return "gzip"
	case archiveBZ2:
		return "bzip2"
	case archiveXZ:
		return "xz"
	case archiveZST:
		return "zstd"
	}
	if v > 0 {
		return "faw"
	}
	return "zip"
}

func hasAnyPrefix(b []byte, prefixes ...string) bool {
	for _, p := range prefixes {
		if len(b) >= len(p) && string(b[:len(p)]) == p {
			return true
		}
	}
	return false
}

func isoMagicAt(f *os.File) bool {
	var magic [5]byte
	if _, e := f.ReadAt(magic[:], 32769); e != nil {
		return false
	}
	return string(magic[:]) == "CD001"
}

// tarHeaderValid checks the classic TAR header checksum (unsigned or signed).
func tarHeaderValid(b []byte) bool {
	if len(b) < 512 || b[0] == 0 {
		return false
	}
	field := strings.Trim(string(b[148:156]), " \x00")
	if field == "" {
		return false
	}
	stored, err := strconv.ParseInt(field, 8, 64)
	if err != nil {
		return false
	}
	var unsigned, signed int64
	for i, c := range b[:512] {
		if i >= 148 && i < 156 {
			c = ' '
		}
		unsigned += int64(c)
		signed += int64(int8(c))
	}
	return stored == unsigned || stored == signed
}

// detectExternalKind classifies a file by magic bytes first and by extension
// as a fallback (so truncated archives still open as archives and report an
// honest read error instead of being treated as plain files).
func detectExternalKind(f *os.File, head []byte, ext string) int {
	switch {
	case hasAnyPrefix(head, "PK\x03\x04", "PK\x05\x06", "PK\x07\x08"):
		return archiveZIP
	case hasAnyPrefix(head, "Rar!\x1a\x07\x00", "Rar!\x1a\x07\x01\x00"):
		return archiveRAR
	case hasAnyPrefix(head, "7z\xbc\xaf\x27\x1c"):
		return archive7z
	case len(head) >= 3 && head[0] == 0x1f && head[1] == 0x8b:
		return archiveGZ
	case len(head) >= 4 && head[0] == 'B' && head[1] == 'Z' && head[2] == 'h' && head[3] >= '1' && head[3] <= '9':
		return archiveBZ2
	case hasAnyPrefix(head, "\xfd7zXZ\x00"):
		return archiveXZ
	case hasAnyPrefix(head, "\x28\xb5\x2f\xfd"):
		return archiveZST
	case len(head) >= 265 && string(head[257:262]) == "ustar":
		return archiveTAR
	case f != nil && isoMagicAt(f):
		return archiveISO
	}
	if tarHeaderValid(head) {
		return archiveTAR
	}
	switch ext {
	case ".zip":
		return archiveZIP
	case ".rar":
		return archiveRAR
	case ".7z":
		return archive7z
	case ".iso":
		return archiveISO
	case ".tar":
		return archiveTAR
	case ".gz", ".tgz":
		return archiveGZ
	case ".bz2", ".tbz2", ".tbz":
		return archiveBZ2
	case ".xz", ".txz":
		return archiveXZ
	case ".zst", ".tzst":
		return archiveZST
	}
	return 0
}

// externalName cleans separators and dot segments the same way zipName does.
func externalName(raw string) (string, error) {
	raw = strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(raw, "/") {
		return "", errors.New(tr("Абсолютный путь в архиве запрещён"))
	}
	trailing := strings.HasSuffix(raw, "/")
	parts := strings.Split(raw, "/")
	clean := make([]string, 0, len(parts))
	for _, p := range parts {
		switch p {
		case "", ".":
			continue
		case "..":
			return "", errors.New(tr("Выход из папки архива запрещён"))
		}
		clean = append(clean, p)
	}
	if len(clean) == 0 {
		if trailing {
			return "", nil
		}
		return "", errors.New(tr("Пустой путь в архиве"))
	}
	name := strings.Join(clean, "/")
	if trailing {
		name += "/"
	}
	return name, nil
}

func externalReadError(e error) error {
	if e == nil {
		return nil
	}
	return fmt.Errorf(tr("Ошибка чтения архива: %w"), e)
}

func encryptedArchiveError() error {
	return &nestedReasonError{reason: "nested_container_unsupported", err: errors.New(tr("Архив с паролем пока не поддерживается"))}
}

// openExternalReaderAt opens a native external container from random-access
// bytes or a private Temp file (nested-container streaming API).
func openExternalReaderAt(ra io.ReaderAt, size int64, name string, kind int) (externalReader, error) {
	if size < 0 || size > int64(maxTotal)+(1<<30) {
		return nil, nestedLimitErr(errors.New(tr("Слишком большой или неподдерживаемый файл")))
	}
	switch kind {
	case archiveRAR:
		return openRARExternalAt(ra, size)
	case archive7z:
		return open7zExternalAt(ra, size)
	case archiveISO:
		return openISOExternalAt(ra, size)
	case archiveTAR, archiveGZ, archiveBZ2, archiveXZ, archiveZST:
		return openStreamExternalFromReader(io.NewSectionReader(ra, 0, size), kind, name, nil)
	}
	return nil, errors.New(tr("Неподдерживаемая версия архива"))
}

func openExternalReader(p string, kind int, progress report) (externalReader, error) {
	st, e := os.Stat(p)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > int64(maxTotal)+(1<<30) {
		return nil, errors.New(tr("Слишком большой или неподдерживаемый файл"))
	}
	switch kind {
	case archiveRAR:
		return openRARExternal(p)
	case archive7z:
		return open7zExternal(p)
	case archiveISO:
		return openISOExternal(p)
	case archiveTAR, archiveGZ, archiveBZ2, archiveXZ, archiveZST:
		return openStreamExternal(p, kind)
	}
	return nil, errors.New(tr("Неподдерживаемая версия архива"))
}

// scanExternalCatalogue lists entries without decoding file contents.
func scanExternalCatalogue(ctx context.Context, p string, kind int, progress report) ([]archiveEntry, error) {
	var out []archiveEntry
	e := walkExternal(ctx, p, kind, "", progress, func(a archiveEntry) { out = append(out, a) }, true)
	if e != nil {
		return nil, e
	}
	return out, nil
}

// walkExternal reads an external archive. In catalogueOnly mode only metadata
// is listed (no decoding, no sink). Otherwise entries are decoded through the
// extraction sink exactly like ZIP/FAW: destination writes, CustomAV scanning,
// selected-entry preview and selective extraction all share this path.
func walkExternal(ctx context.Context, p string, kind int, dest string, progress report, visit entryVisitor, catalogueOnly bool) (err error) {
	if progress == nil {
		progress = func(int, string) {}
	}
	r, e := openExternalReader(p, kind, progress)
	if e != nil {
		return e
	}
	defer r.Close()

	var sink *extractionSink
	if !catalogueOnly {
		sink, e = newExtractionSink(ctx, dest)
		if e != nil {
			return e
		}
		sink.selected = selectedName(ctx)
		defer sink.cleanup()
	}
	limits := extractLimitsFrom(ctx)
	guard := newNameGuard()
	seen := map[string]archiveEntry{}
	var total uint64
	var unknownTotal bool
	count := 0
	found := true
	if sink != nil && sink.selected != "" {
		found = false
	}
	buffer := make([]byte, 128*1024)
	counter := &copying{ctx: ctx, total: 0, report: progress}
	emitWorkProgress(ctx, "read", 0, 0)
	for {
		if e = check(ctx); e != nil {
			return e
		}
		meta, ne := r.Next()
		if ne == io.EOF {
			break
		}
		if ne != nil {
			return ne
		}
		if e = check(ctx); e != nil {
			return e
		}
		raw := meta.Name
		name, ne := externalName(raw)
		if ne != nil {
			return ne
		}
		if name == "" {
			continue
		}
		meta.Name = name
		meta.Directory = meta.Directory || strings.HasSuffix(name, "/")
		if meta.Directory {
			meta.Size = 0
			meta.SizeKnown = false
		}
		name, ne = safeName(name)
		if ne != nil {
			return ne
		}
		meta.Name = name
		if e = limits.checkDepth(name); e != nil {
			return e
		}
		count++
		if count > limits.MaxFiles {
			if limits.MaxFiles == maxFiles {
				return errors.New(tr("Слишком много элементов архива"))
			}
			return errors.New(tr("Превышен заданный лимит распаковки"))
		}
		key := strings.ToLower(name)
		if old, ok := seen[key]; ok {
			if old.Directory && meta.Directory && old.Name == name {
				continue
			}
			return errors.New(tr("Дублирующийся или неоднозначный путь в архиве"))
		}
		if e = guard.validate(name, meta.Directory); e != nil {
			return e
		}
		if !meta.Directory {
			if meta.SizeKnown && (meta.Size > limits.MaxEntryBytes || meta.Size > limits.MaxTotalBytes-total) {
				return limits.sizeError()
			}
		}
		seen[key] = meta
		if !meta.Directory {
			if meta.SizeKnown {
				total += meta.Size
			} else {
				unknownTotal = true
			}
		}
		if visit != nil {
			visit(meta)
		}
		if meta.Directory {
			if sink != nil {
				if e = sink.directory(name); e != nil {
					return e
				}
				if meta.DateKnown && meta.Modified != 0 {
					sink.directoryTimestamp(name, time.Unix(meta.Modified, 0))
				}
			}
			continue
		}
		if catalogueOnly {
			continue
		}
		if sink.selected != "" && name != sink.selected {
			// Random-access formats skip unselected entries for free;
			// sequential ones must be drained to reach the next entry.
			if r.Random() {
				continue
			}
		} else if sink.selected != "" && name == sink.selected {
			found = true
		}
		src, oe := r.Open()
		if oe != nil {
			return oe
		}
		out, fe := sink.file(name)
		if fe != nil {
			src.Close()
			return fe
		}
		counter.total = int64(total)
		if unknownTotal && !meta.SizeKnown {
			counter.total = 0
		}
		counter.label = tr("Распаковка: ") + name
		var srcReader io.Reader = src
		if meta.SizeKnown {
			srcReader = io.LimitReader(src, int64(meta.Size)+1)
		} else {
			// Unknown declared size: enforce the per-file limit while reading.
			srcReader = &externalLimitReader{r: src, left: int64(limits.MaxEntryBytes) + 1}
		}
		var n int64
		var ce error
		n, ce = io.CopyBuffer(io.MultiWriter(out, counter), srcReader, buffer)
		se := src.Close()
		wc := out.Close()
		if ce != nil {
			return fmt.Errorf("%s: %w", name, ce)
		}
		if se != nil {
			return fmt.Errorf("%s: %w", name, se)
		}
		if wc != nil {
			return wc
		}
		if meta.SizeKnown {
			if uint64(n) != meta.Size {
				return errors.New(tr("Размер файла не совпадает с каталогом архива"))
			}
		} else {
			if uint64(n) > limits.MaxEntryBytes {
				return limits.sizeError()
			}
			if uint64(n) > limits.MaxTotalBytes-total {
				return limits.sizeError()
			}
			total += uint64(n)
		}
		if meta.DateKnown && meta.Modified != 0 {
			sink.timestamp(name, time.Unix(meta.Modified, 0))
		}
	}
	if catalogueOnly {
		return nil
	}
	if sink.selected != "" && !found {
		return errors.New(tr("Файл отсутствует в архиве"))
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

// externalLimitReader fails once more than maxSingle bytes are produced by a
// stream whose declared size is unknown.
type externalLimitReader struct {
	r    io.Reader
	left int64
}

func (l *externalLimitReader) Read(p []byte) (int, error) {
	if l.left <= 0 {
		return 0, errors.New(tr("Превышен безопасный лимит распаковки: 8 ГиБ/файл, 20 ГиБ/архив"))
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, e := l.r.Read(p)
	l.left -= int64(n)
	return n, e
}
