package main

// Nested-container streaming API for CustomAV (external formats only: RAR,
// 7z, ISO 9660, TAR and gzip/bzip2/xz/zstd streams). A source may be in-memory
// bytes (ordinary <=16 MiB sample, no temporary file) or random-access storage
// (typically an inert container spooled by the caller into a private Temp
// file). Decoded entries are delivered through a callback; no target entries
// are written to disk here.
import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
)

// nestedSource describes one nested container. Precedence: Data (in memory),
// then File (Size from Stat when Size <= 0), then ReaderAt + Size.
type nestedSource struct {
	Name     string
	KindHint int
	Data     []byte
	File     *os.File
	ReaderAt io.ReaderAt
	Size     int64
}

var errNestedNotAContainer = errors.New("not a supported external archive container")

// nestedReasonError preserves the original error text and Unwrap chain while
// carrying an approved CustomAV coverage reason.
type nestedReasonError struct {
	reason string
	err    error
}

func (e *nestedReasonError) Error() string {
	if e == nil || e.err == nil {
		return ""
	}
	return e.err.Error()
}
func (e *nestedReasonError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func newNestedReason(reason string, err error) error {
	if err == nil {
		return &nestedReasonError{reason: reason}
	}
	return &nestedReasonError{reason: reason, err: err}
}

func nestedLimitErr(err error) error { return newNestedReason("nested_limit", err) }

// nestedFormatName mirrors the top-level report container_format for the
// external kinds (a .tar.gz payload reports its top-level kind "gzip").
func nestedFormatName(kind int) string {
	switch kind {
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
	return ""
}

// nestedKind classifies an external container by magic bytes first and by
// extension as a fallback. head should be the first up to 512 bytes. ZIP/FAW
// magic returns ok=false (those formats have their own nested handlers). If a
// magic/extension identifies an external container but the payload is broken,
// ok is still true so walking can report parse_error instead of "not a
// container".
func nestedKind(name string, head []byte) (kind int, ok bool) {
	if hasAnyPrefix(head, "PK\x03\x04", "PK\x05\x06", "PK\x07\x08") || hasAnyPrefix(head, string(fawMagic[:])) {
		return 0, false
	}
	switch {
	case hasAnyPrefix(head, "Rar!\x1a\x07\x00", "Rar!\x1a\x07\x01\x00"):
		return archiveRAR, true
	case hasAnyPrefix(head, "7z\xbc\xaf\x27\x1c"):
		return archive7z, true
	case len(head) >= 3 && head[0] == 0x1f && head[1] == 0x8b:
		return archiveGZ, true
	case len(head) >= 4 && head[0] == 'B' && head[1] == 'Z' && head[2] == 'h' && head[3] >= '1' && head[3] <= '9':
		return archiveBZ2, true
	case hasAnyPrefix(head, "\xfd7zXZ\x00"):
		return archiveXZ, true
	case hasAnyPrefix(head, "\x28\xb5\x2f\xfd"):
		return archiveZST, true
	case len(head) >= 265 && string(head[257:262]) == "ustar":
		return archiveTAR, true
	case len(head) >= 32774 && string(head[32769:32774]) == "CD001":
		return archiveISO, true
	case tarHeaderValid(head):
		return archiveTAR, true
	}
	ext := strings.ToLower(pathExt(name))
	switch ext {
	case ".rar":
		return archiveRAR, true
	case ".7z":
		return archive7z, true
	case ".iso":
		return archiveISO, true
	case ".tar":
		return archiveTAR, true
	case ".gz", ".tgz":
		return archiveGZ, true
	case ".bz2", ".tbz2", ".tbz":
		return archiveBZ2, true
	case ".xz", ".txz":
		return archiveXZ, true
	case ".zst", ".tzst":
		return archiveZST, true
	}
	return 0, false
}

func pathExt(name string) string {
	base := strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	if i := strings.LastIndex(base, "."); i >= 0 {
		return base[i:]
	}
	return ""
}

// nestedErrReason maps an API error to the approved coverage skipped_type.
// Callback-originated errors that CustomAV owns (file_limit/byte_limit/etc.)
// should be handled before calling this helper; the reader returns them
// unchanged.
func nestedErrReason(err error) string {
	if err == nil || errors.Is(err, errNestedNotAContainer) {
		return ""
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "scan_cancelled"
	}
	var nre *nestedReasonError
	if errors.As(err, &nre) {
		return nre.reason
	}
	s := strings.ToLower(err.Error())
	if containsAnyLower(s, "unsupported", "not supported", "not implemented", "unknown method", "unknown compression", "invalid method", "encrypted", "password") {
		return "nested_container_unsupported"
	}
	if containsAnyLower(s, "too many directory entries", "directory budget", "too many iso entries", "reader limit") {
		return "nested_limit"
	}
	return "parse_error"
}

func containsAnyLower(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// classifyNestedReaderError gives every reader-originated error a stable
// approved reason while keeping its original text and Unwrap identity.
func classifyNestedReaderError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errNestedNotAContainer) {
		return err
	}
	var nre *nestedReasonError
	if errors.As(err, &nre) {
		return err
	}
	s := strings.ToLower(err.Error())
	if containsAnyLower(s, "unsupported", "not supported", "not implemented", "unknown method", "unknown compression", "invalid method", "unsupported version") {
		return newNestedReason("nested_container_unsupported", err)
	}
	if containsAnyLower(s, "too many directory entries", "directory budget", "too many iso entries", "reader limit") {
		return newNestedReason("nested_limit", err)
	}
	return newNestedReason("parse_error", err)
}

// nestedSourceRA resolves a source to random access plus size without copying.
func nestedSourceRA(src nestedSource) (io.ReaderAt, int64, error) {
	if src.Data != nil {
		return bytes.NewReader(src.Data), int64(len(src.Data)), nil
	}
	if src.File != nil {
		size := src.Size
		if size <= 0 {
			st, e := src.File.Stat()
			if e != nil {
				return nil, 0, e
			}
			size = st.Size()
		}
		if size < 0 {
			return nil, 0, nestedLimitErr(errors.New(tr("Слишком большой или неподдерживаемый файл")))
		}
		return src.File, size, nil
	}
	if src.ReaderAt == nil {
		return nil, 0, errors.New("nested source has no data")
	}
	if src.Size < 0 {
		return nil, 0, nestedLimitErr(errors.New(tr("Слишком большой или неподдерживаемый файл")))
	}
	return src.ReaderAt, src.Size, nil
}

// nestedSourceKind performs full detection, including the ISO magic at offset
// 32769 that is outside the 512-byte head passed to nestedKind.
func nestedSourceKind(src nestedSource) (int, bool) {
	if src.KindHint != 0 {
		if supportedExternal(src.KindHint) {
			return src.KindHint, true
		}
		return 0, false
	}
	ra, size, e := nestedSourceRA(src)
	if e != nil {
		return 0, false
	}
	head := make([]byte, 512)
	var n int
	if src.Data != nil {
		n = copy(head, src.Data[:min(512, len(src.Data))])
	} else {
		n, _ = ra.ReadAt(head, 0)
		if n < 0 {
			n = 0
		}
	}
	if k, ok := nestedKind(src.Name, head[:n]); ok {
		return k, true
	}
	if size >= 32774 {
		var magic [5]byte
		if _, e := ra.ReadAt(magic[:], 32769); e == nil && string(magic[:]) == "CD001" {
			return archiveISO, true
		}
	}
	return 0, false
}

// walkNestedArchive decodes an external container source and invokes visit for
// every catalogue entry in archive order, including directories. For a regular
// entry open streams exactly that entry; it is single-use and reading surfaces
// CRC/size errors. If visit returns nil without consuming the whole entry the
// reader drains and validates it before continuing; if visit returns an error
// the walk stops immediately and returns that error unchanged.
func walkNestedArchive(ctx context.Context, src nestedSource, visit func(ctx context.Context, entry archiveEntry, open func(context.Context) (io.ReadCloser, error)) error) (format string, err error) {
	if visit == nil {
		return "", errors.New("nil nested visitor")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if e := check(ctx); e != nil {
		return "", e
	}
	kind, ok := nestedSourceKind(src)
	if !ok {
		return "", errNestedNotAContainer
	}
	format = nestedFormatName(kind)
	ra, size, e := nestedSourceRA(src)
	if e != nil {
		return format, classifyNestedReaderError(e)
	}
	if size > int64(maxTotal)+(1<<30) {
		return format, nestedLimitErr(errors.New(tr("Слишком большой или неподдерживаемый файл")))
	}
	r, e := openExternalReaderAt(ra, size, src.Name, kind)
	if e != nil {
		return format, classifyNestedReaderError(e)
	}
	defer r.Close()

	guard := newNameGuard()
	seen := map[string]archiveEntry{}
	var total uint64
	count := 0
	drainBuf := make([]byte, 32<<10)
	for {
		if e := check(ctx); e != nil {
			return format, e
		}
		meta, ne := r.Next()
		if ne == io.EOF {
			break
		}
		if ne != nil {
			return format, classifyNestedReaderError(ne)
		}
		if e := check(ctx); e != nil {
			return format, e
		}
		raw := meta.Name
		name, ne := externalName(raw)
		if ne != nil {
			return format, classifyNestedReaderError(ne)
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
			return format, classifyNestedReaderError(ne)
		}
		meta.Name = name
		count++
		if count > maxFiles {
			return format, nestedLimitErr(errors.New(tr("Слишком много элементов архива")))
		}
		key := strings.ToLower(name)
		if old, exists := seen[key]; exists {
			if old.Directory && meta.Directory && old.Name == name {
				continue
			}
			return format, classifyNestedReaderError(errors.New(tr("Дублирующийся или неоднозначный путь в архиве")))
		}
		if e := guard.validate(name, meta.Directory); e != nil {
			return format, classifyNestedReaderError(e)
		}
		if !meta.Directory && meta.SizeKnown {
			if meta.Size > maxSingle || meta.Size > maxTotal-total {
				return format, nestedLimitErr(errors.New(tr("Превышен безопасный лимит распаковки: 8 ГиБ/файл, 20 ГиБ/архив")))
			}
		}
		seen[key] = meta
		if !meta.Directory && meta.SizeKnown {
			total += meta.Size
		}
		if meta.Directory {
			if e := visit(ctx, meta, func(context.Context) (io.ReadCloser, error) {
				return io.NopCloser(strings.NewReader("")), nil
			}); e != nil {
				return format, e
			}
			continue
		}
		h := &nestedEntryHandle{walkCtx: ctx, meta: meta, buf: drainBuf}
		if !meta.SizeKnown {
			allowed := maxSingle
			if rem := maxTotal - total; allowed > rem {
				allowed = rem
			}
			h.unknownAllowed = allowed
		}
		open := func(cctx context.Context) (io.ReadCloser, error) {
			if cctx == nil {
				cctx = context.Background()
			}
			if h.opened {
				if h.openErr != nil {
					return nil, h.openErr
				}
				return nil, errors.New("entry stream already opened")
			}
			h.opened = true
			if e := check(h.walkCtx); e != nil {
				h.openErr = e
				return nil, e
			}
			if e := check(cctx); e != nil {
				h.openErr = e
				return nil, e
			}
			rc, oe := r.Open()
			if oe != nil {
				h.openErr = classifyNestedReaderError(oe)
				return nil, h.openErr
			}
			h.ctx = cctx
			h.src = rc
			return h, nil
		}
		verr := visit(ctx, meta, open)
		if verr != nil {
			h.abort()
			return format, verr
		}
		if !h.opened {
			if _, oe := open(ctx); oe != nil {
				h.abort()
				return format, h.openErr
			}
		} else if h.openErr != nil {
			h.abort()
			return format, h.openErr
		}
		if e := h.finish(); e != nil {
			return format, e
		}
		if !meta.SizeKnown {
			if h.n > maxSingle || h.n > maxTotal-total {
				return format, nestedLimitErr(errors.New(tr("Превышен безопасный лимит распаковки: 8 ГиБ/файл, 20 ГиБ/архив")))
			}
			total += h.n
		}
	}
	return format, nil
}

// nestedEntryHandle is both the reader returned by open and the validation
// state drained by the walk after the visitor returns.
type nestedEntryHandle struct {
	walkCtx        context.Context
	ctx            context.Context
	src            io.ReadCloser
	meta           archiveEntry
	opened         bool
	openErr        error
	closed         bool
	done           bool
	err            error
	n              uint64
	unknownAllowed uint64
	buf            []byte
}

func (h *nestedEntryHandle) Read(p []byte) (int, error) {
	if h.closed {
		return 0, errors.New("read after close")
	}
	return h.read(p)
}

func (h *nestedEntryHandle) Close() error {
	if h == nil {
		return nil
	}
	h.closed = true
	return nil
}

func (h *nestedEntryHandle) read(p []byte) (int, error) {
	if h.done {
		return 0, io.EOF
	}
	if h.err != nil {
		return 0, h.err
	}
	if e := check(h.walkCtx); e != nil {
		h.err = e
		return 0, e
	}
	if e := check(h.ctx); e != nil {
		h.err = e
		return 0, e
	}
	if h.src == nil {
		h.err = errors.New("entry stream is not open")
		return 0, h.err
	}
	if h.meta.SizeKnown {
		if h.n > h.meta.Size {
			h.err = classifyNestedReaderError(errors.New(tr("Размер файла не совпадает с каталогом архива")))
			return 0, h.err
		}
		if h.n == h.meta.Size {
			var extra [1]byte
			k, e := h.src.Read(extra[:])
			if k > 0 {
				h.err = classifyNestedReaderError(errors.New(tr("Размер файла не совпадает с каталогом архива")))
				return 0, h.err
			}
			if e != nil && e != io.EOF {
				h.err = classifyNestedReaderError(e)
				return 0, h.err
			}
			h.done = true
			return 0, io.EOF
		}
		want := h.meta.Size - h.n
		if uint64(len(p)) > want {
			p = p[:want]
		}
		if len(p) == 0 {
			return 0, nil
		}
		n, e := h.src.Read(p)
		h.n += uint64(n)
		if e == io.EOF {
			if h.n < h.meta.Size {
				h.err = classifyNestedReaderError(errors.New(tr("Размер файла не совпадает с каталогом архива")))
				return n, h.err
			}
			h.done = true
			return n, io.EOF
		}
		if e != nil {
			h.err = classifyNestedReaderError(e)
			return n, h.err
		}
		return n, nil
	}
	// Unknown declared size: enforce the per-file/remaining aggregate limit
	// while reading, allowing one probe byte to detect an overflow.
	if h.n >= h.unknownAllowed {
		var extra [1]byte
		k, e := h.src.Read(extra[:])
		if k > 0 {
			h.err = nestedLimitErr(errors.New(tr("Превышен безопасный лимит распаковки: 8 ГиБ/файл, 20 ГиБ/архив")))
			return 0, h.err
		}
		if e != nil && e != io.EOF {
			h.err = classifyNestedReaderError(e)
			return 0, h.err
		}
		h.done = true
		return 0, io.EOF
	}
	want := h.unknownAllowed - h.n
	if uint64(len(p)) > want {
		p = p[:want]
	}
	if len(p) == 0 {
		return 0, nil
	}
	n, e := h.src.Read(p)
	h.n += uint64(n)
	if e == io.EOF {
		h.done = true
		return n, io.EOF
	}
	if e != nil {
		h.err = classifyNestedReaderError(e)
		return n, h.err
	}
	return n, nil
}

func (h *nestedEntryHandle) closeSrc() error {
	if h.src == nil {
		return nil
	}
	src := h.src
	h.src = nil
	return src.Close()
}

func (h *nestedEntryHandle) abort() {
	if h.src != nil {
		h.src.Close()
		h.src = nil
	}
}

// finish drains any unread bytes (validating CRC/size and advancing sequential
// readers), then closes the entry stream.
func (h *nestedEntryHandle) finish() error {
	if h.err != nil {
		h.abort()
		return h.err
	}
	for !h.done {
		if e := check(h.walkCtx); e != nil {
			h.abort()
			return e
		}
		if _, e := h.read(h.buf); e == io.EOF {
			break
		} else if e != nil {
			h.abort()
			return e
		}
	}
	if e := h.closeSrc(); e != nil {
		ce := classifyNestedReaderError(e)
		if h.err == nil {
			h.err = ce
		}
		return ce
	}
	if h.err != nil {
		return h.err
	}
	return nil
}
