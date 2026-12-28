package faw4

// FAW 4: solid blocks with selectable codec (Zstandard / LZMA2-XZ / auto),
// optional AES-256-GCM encryption of blocks and catalogue, optional
// Reed-Solomon recovery record and multi-volume splitting.
// The wire format and its limitations are documented in docs/FAW4.md.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"engine/v2"
)

const (
	faw4Version        = 4
	faw4HeaderSize     = 128
	faw4TrailerSize    = 128
	faw4CatalogueLimit = 64 << 20
	faw4KDFIterations  = 600000
	faw4MinKDFIters    = 1000
	faw4MaxKDFIters    = 5_000_000
	faw4MaxPasswordLen = 1024
	faw4MaxVolumes     = 4096
	// KDF ids stored at header byte 48. Id 0 is the implicit legacy PBKDF2
	// layout (all reserved bytes zero, alpha 0.20-0.23), id 1 explicit
	// PBKDF2-HMAC-SHA256, id 2 scrypt (RFC 7914).
	faw4KDFLegacy = 0
	faw4KDFPBKDF2 = 1
	faw4KDFScrypt = 2
	// Default scrypt parameters for new encrypted archives: N=2^15, r=8, p=1
	// (128*N*r = 32 MiB).
	faw4ScryptLogN      = 15
	faw4ScryptR         = 8
	faw4ScryptP         = 1
	faw4ScryptMinLogN   = 10
	faw4ScryptMaxLogN   = 20
	faw4ScryptMinR      = 1
	faw4ScryptMaxR      = 32
	faw4ScryptMinP      = 1
	faw4ScryptMaxP      = 8
	faw4ScryptMaxMem    = 128 << 20
	faw4ScryptMaxWork   = 1 << 20
	faw4HeaderKDFOffset = 48
)

const (
	faw4FlagEncrypted = 1 << 0
	faw4FlagRecovery  = 1 << 1
)

const (
	faw4CodecRaw  = 0
	faw4CodecZstd = 1
	faw4CodecXZ   = 2
)

const (
	faw4FrameData        = 1
	faw4FrameCatalogue   = 2
	faw4CatalogueCounter = 0xFFFFFFFF
)

const (
	faw4BlockFast     = 4 << 20
	faw4BlockBalanced = 8 << 20
	faw4BlockMax      = 16 << 20
)

var faw4TrailerMagic = [8]byte{'F', 'A', 'W', '4', 'T', 'R', 'L', '1'}
var faw4CatalogueMagic = [8]byte{'F', 'W', '4', 'C', 'A', 'T', '0', '1'}

// errArchivePasswordRequired is returned when an encrypted FAW 4 archive is
// opened without a password.
var errArchivePasswordRequired = errors.New("Архив защищён паролем: введите пароль")

// errWrongArchivePassword is returned when AES-GCM authentication of the
// encrypted FAW 4 catalogue fails.
var errWrongArchivePassword = errors.New("Неверный пароль архива")

// faw4Options are the FAW 4 pack/read options passed through context so the
// existing public entry point signatures stay unchanged.
type faw4Options struct {
	Codec           string /* "zstd" | "lzma2" | "auto" */
	RecoveryPercent int    /* 0..5 */
	VolumeSize      int64  /* bytes, 0 = off */
	Password        string
	KDF             string /* ""/"scrypt" (default) | "pbkdf2" | "legacy" (PBKDF2 id 0, tests/old compat) */
	NoSync          bool   /* skip fsync of temp archive/volumes before publish (benchmarks/trade-off) */
}

type faw4OptionsKey struct{}

func withFAW4Options(ctx context.Context, o faw4Options) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, faw4OptionsKey{}, o)
}

func faw4OptionsFrom(ctx context.Context) faw4Options {
	if ctx == nil {
		return faw4Options{}
	}
	o, _ := ctx.Value(faw4OptionsKey{}).(faw4Options)
	return o
}

// faw4Tr routes FAW 4 messages through the common localization table; keys
// that are not translated yet fall back to the Russian source string.
func faw4Tr(s string) string { return tr(s) }

func faw4NormalizeCodec(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "auto":
		return "auto", nil
	case "zstd", "zstandard":
		return "zstd", nil
	case "lzma2", "xz", "lzma":
		return "lzma2", nil
	default:
		return "", fmt.Errorf("неизвестный кодек FAW 4: %q", s)
	}
}

func faw4CodecHint(s string) byte {
	switch s {
	case "zstd":
		return 1
	case "lzma2":
		return 2
	default:
		return 0
	}
}

// faw4BlockSizeForLevel maps levels 1-4 to 4 MiB fast blocks, 5-7 to 8 MiB
// balanced blocks and 8-9 to 16 MiB maximum blocks.
func faw4BlockSizeForLevel(level int) int {
	if level <= 4 {
		return faw4BlockFast
	}
	if level <= 7 {
		return faw4BlockBalanced
	}
	return faw4BlockMax
}

func faw4LevelQuality(level int) engine.ZstdLevel {
	if level <= 3 {
		return engine.ZstdFastest
	}
	if level <= 6 {
		return engine.ZstdDefault
	}
	return engine.ZstdBest
}

// faw4Header is the fixed 128-byte archive header.
type faw4Header struct {
	Flags         uint16
	CodecHint     byte
	BlockSize     uint32
	KDFIterations uint32
	Salt          [16]byte
	BaseNonce     [8]byte
	KDF           byte
	ScryptLogN    byte
	ScryptR       byte
	ScryptP       byte
	raw           [faw4HeaderSize]byte
}

func (h *faw4Header) build() []byte {
	b := h.raw[:]
	for i := range b {
		b[i] = 0
	}
	copy(b[0:8], fawMagic[:])
	binary.LittleEndian.PutUint16(b[8:10], faw4Version)
	binary.LittleEndian.PutUint16(b[10:12], faw4HeaderSize)
	binary.LittleEndian.PutUint16(b[12:14], h.Flags)
	b[14] = h.CodecHint
	b[15] = 0
	binary.LittleEndian.PutUint32(b[16:20], h.BlockSize)
	binary.LittleEndian.PutUint32(b[20:24], h.KDFIterations)
	copy(b[24:40], h.Salt[:])
	copy(b[40:48], h.BaseNonce[:])
	b[48] = h.KDF
	b[49] = h.ScryptLogN
	b[50] = h.ScryptR
	b[51] = h.ScryptP
	binary.LittleEndian.PutUint32(b[124:128], crc32.ChecksumIEEE(b[:124]))
	return b
}

func (h *faw4Header) parse(raw []byte) error {
	bad := errors.New("Повреждён заголовок FAW 4")
	if len(raw) != faw4HeaderSize {
		return bad
	}
	if !equalBytes(raw[:8], fawMagic[:]) || binary.LittleEndian.Uint16(raw[8:10]) != faw4Version ||
		binary.LittleEndian.Uint16(raw[10:12]) != faw4HeaderSize ||
		binary.LittleEndian.Uint32(raw[124:128]) != crc32.ChecksumIEEE(raw[:124]) {
		return bad
	}
	for _, v := range raw[52:124] {
		if v != 0 {
			return bad
		}
	}
	h.Flags = binary.LittleEndian.Uint16(raw[12:14])
	if h.Flags&^(faw4FlagEncrypted|faw4FlagRecovery) != 0 || raw[15] != 0 {
		return bad
	}
	h.CodecHint = raw[14]
	if h.CodecHint > 2 {
		return bad
	}
	h.BlockSize = binary.LittleEndian.Uint32(raw[16:20])
	if h.BlockSize != faw4BlockFast && h.BlockSize != faw4BlockBalanced && h.BlockSize != faw4BlockMax {
		return bad
	}
	h.KDFIterations = binary.LittleEndian.Uint32(raw[20:24])
	copy(h.Salt[:], raw[24:40])
	copy(h.BaseNonce[:], raw[40:48])
	h.KDF = raw[48]
	h.ScryptLogN = raw[49]
	h.ScryptR = raw[50]
	h.ScryptP = raw[51]
	if h.Flags&faw4FlagEncrypted != 0 {
		if h.Salt == ([16]byte{}) {
			return bad
		}
		switch h.KDF {
		case faw4KDFLegacy, faw4KDFPBKDF2:
			if h.ScryptLogN != 0 || h.ScryptR != 0 || h.ScryptP != 0 {
				return bad
			}
			if h.KDFIterations < faw4MinKDFIters || h.KDFIterations > faw4MaxKDFIters {
				return bad
			}
		case faw4KDFScrypt:
			if h.KDFIterations != 0 {
				return bad
			}
			if e := faw4ValidateScryptParams(h.ScryptLogN, h.ScryptR, h.ScryptP); e != nil {
				return e
			}
		default:
			return errors.New("Неподдерживаемый KDF FAW 4")
		}
	} else if h.KDFIterations != 0 || h.Salt != ([16]byte{}) || h.BaseNonce != ([8]byte{}) ||
		h.KDF != 0 || h.ScryptLogN != 0 || h.ScryptR != 0 || h.ScryptP != 0 {
		return bad
	}
	copy(h.raw[:], raw)
	return nil
}

// faw4Trailer is the fixed 128-byte trailer at the very end of the logical
// archive stream (after all volumes are joined).
type faw4Trailer struct {
	CatalogueOffset uint64
	CatalogueStored uint64
	RecoveryOffset  uint64
	RecoveryStored  uint64
	CatalogueCodec  uint32
	raw             [faw4TrailerSize]byte
}

func (t *faw4Trailer) build(header, catStored []byte) []byte {
	b := t.raw[:]
	for i := range b {
		b[i] = 0
	}
	copy(b[0:8], faw4TrailerMagic[:])
	binary.LittleEndian.PutUint64(b[8:16], t.CatalogueOffset)
	binary.LittleEndian.PutUint64(b[16:24], t.CatalogueStored)
	binary.LittleEndian.PutUint64(b[24:32], t.RecoveryOffset)
	binary.LittleEndian.PutUint64(b[32:40], t.RecoveryStored)
	binary.LittleEndian.PutUint32(b[40:44], t.CatalogueCodec)
	binary.LittleEndian.PutUint32(b[44:48], 0)
	// [48:64] zero
	d := sha256.New()
	d.Write(header)
	d.Write(catStored)
	d.Write(b[:64])
	copy(b[64:96], d.Sum(nil))
	// [96:124] zero
	binary.LittleEndian.PutUint32(b[124:128], crc32.ChecksumIEEE(b[:124]))
	return b
}

func (t *faw4Trailer) parse(raw []byte) error {
	if len(raw) != faw4TrailerSize {
		return errors.New("Повреждён конец архива FAW 4")
	}
	if !equalBytes(raw[:8], faw4TrailerMagic[:]) || binary.LittleEndian.Uint32(raw[124:128]) != crc32.ChecksumIEEE(raw[:124]) {
		return errors.New("Повреждён конец архива FAW 4")
	}
	if binary.LittleEndian.Uint32(raw[44:48]) != 0 {
		return errors.New("Повреждён конец архива FAW 4")
	}
	for _, i := range [][2]int{{44, 48}, {48, 64}, {96, 124}} {
		for _, v := range raw[i[0]:i[1]] {
			if v != 0 {
				return errors.New("Повреждён конец архива FAW 4")
			}
		}
	}
	t.CatalogueOffset = binary.LittleEndian.Uint64(raw[8:16])
	t.CatalogueStored = binary.LittleEndian.Uint64(raw[16:24])
	t.RecoveryOffset = binary.LittleEndian.Uint64(raw[24:32])
	t.RecoveryStored = binary.LittleEndian.Uint64(raw[32:40])
	t.CatalogueCodec = binary.LittleEndian.Uint32(raw[40:44])
	if t.CatalogueCodec != 0 && t.CatalogueCodec != 1 {
		return errors.New("Повреждён конец архива FAW 4")
	}
	if t.CatalogueOffset < faw4HeaderSize || t.CatalogueStored == 0 || t.CatalogueStored > faw4CatalogueLimit+16 {
		return errors.New("Повреждён конец архива FAW 4")
	}
	if (t.RecoveryStored == 0) != (t.RecoveryOffset == 0) {
		return errors.New("Повреждён конец архива FAW 4")
	}
	limit := uint64(maxTotal) + (1 << 30)
	if t.CatalogueOffset > limit || t.RecoveryOffset > limit || t.RecoveryStored > limit {
		return errors.New("Повреждён конец архива FAW 4")
	}
	copy(t.raw[:], raw)
	return nil
}

// faw4Entry is one catalogue entry plus its raw file hash.
type faw4Entry struct {
	archiveEntry
	Hash  [32]byte
	Start uint64
}

type faw4Block struct {
	Stored uint64
	Raw    uint64
	Codec  byte
	Hash   [32]byte
}

type faw4Catalogue struct {
	Total   uint64
	Blocks  []faw4Block
	Entries []faw4Entry
}

func faw4PutZigzag(w io.Writer, v int64) error {
	return putU(w, uint64(v<<1)^uint64(v>>63))
}

func faw4UnixMode(m os.FileMode) uint32 {
	mode := uint32(m & 0777)
	if m&os.ModeSetuid != 0 {
		mode |= 04000
	}
	if m&os.ModeSetgid != 0 {
		mode |= 02000
	}
	if m&os.ModeSticky != 0 {
		mode |= 01000
	}
	return mode
}

func faw4FileMode(mode uint32) os.FileMode {
	fm := os.FileMode(mode & 0777)
	if mode&04000 != 0 {
		fm |= os.ModeSetuid
	}
	if mode&02000 != 0 {
		fm |= os.ModeSetgid
	}
	if mode&01000 != 0 {
		fm |= os.ModeSticky
	}
	return fm
}

// normalizeFAW4LinkTarget converts Windows separators to '/' and rejects
// absolute, drive-qualified, control-character and oversized targets.
func normalizeFAW4LinkTarget(target string) (string, error) {
	if target == "" || len(target) > 4096 || !utf8.ValidString(target) {
		return "", errors.New("Недопустимая цель символической ссылки FAW 4")
	}
	t := strings.ReplaceAll(target, "\\", "/")
	if strings.HasPrefix(t, "/") || strings.Contains(t, ":") {
		return "", errors.New("Абсолютная цель символической ссылки запрещена")
	}
	for _, r := range t {
		if r < 32 || r == 127 {
			return "", errors.New("Недопустимая цель символической ссылки FAW 4")
		}
	}
	if t == "" {
		return "", errors.New("Недопустимая цель символической ссылки FAW 4")
	}
	return t, nil
}

// validateFAW4SymlinkTarget rejects targets that resolve outside the
// extraction root. target must already use '/' separators (see
// normalizeFAW4LinkTarget).
func validateFAW4SymlinkTarget(name, target string) error {
	t, e := normalizeFAW4LinkTarget(target)
	if e != nil {
		return e
	}
	if t != target {
		return errors.New("Недопустимая цель символической ссылки FAW 4")
	}
	resolved := path.Clean(path.Join(path.Dir(name), t))
	if resolved == ".." || strings.HasPrefix(resolved, "../") || strings.HasPrefix(resolved, "/") {
		return errors.New("Цель символической ссылки выходит за пределы папки распаковки")
	}
	return nil
}

// encodeFAW4Catalogue serializes the catalogue; the caller compresses and
// optionally encrypts the result.
func encodeFAW4Catalogue(cat *faw4Catalogue) ([]byte, error) {
	if cat.Total > maxTotal || len(cat.Entries) > maxFiles {
		return nil, errors.New("Превышен безопасный лимит FAW 4")
	}
	var buf bytes.Buffer
	buf.Write(faw4CatalogueMagic[:])
	if e := putU(&buf, cat.Total); e != nil {
		return nil, e
	}
	if e := putU(&buf, uint64(len(cat.Blocks))); e != nil {
		return nil, e
	}
	names := 0
	for _, b := range cat.Blocks {
		if e := putU(&buf, b.Stored); e != nil {
			return nil, e
		}
		if e := putU(&buf, b.Raw); e != nil {
			return nil, e
		}
		if e := buf.WriteByte(b.Codec); e != nil {
			return nil, e
		}
		buf.Write(b.Hash[:])
	}
	if e := putU(&buf, uint64(len(cat.Entries))); e != nil {
		return nil, e
	}
	var cursor uint64
	for _, a := range cat.Entries {
		kind := byte(2)
		if a.Directory {
			kind = 1
		} else if a.Symlink {
			kind = 3
		}
		if e := buf.WriteByte(kind); e != nil {
			return nil, e
		}
		names += len(a.Name)
		if names > fawMaxNames || len(a.Name) == 0 || len(a.Name) > 3000 {
			return nil, errors.New("Слишком много имён")
		}
		if e := putU(&buf, uint64(len(a.Name))); e != nil {
			return nil, e
		}
		buf.WriteString(a.Name)
		if e := faw4PutZigzag(&buf, a.Modified); e != nil {
			return nil, e
		}
		if e := putU(&buf, uint64(a.Mode&07777)); e != nil {
			return nil, e
		}
		switch kind {
		case 2:
			if e := putU(&buf, a.Size); e != nil {
				return nil, e
			}
			buf.Write(a.Hash[:])
			cursor += a.Size
		case 3:
			if len(a.Link) == 0 || len(a.Link) > 4096 {
				return nil, errors.New("Недопустимая цель символической ссылки FAW 4")
			}
			if e := putU(&buf, uint64(len(a.Link))); e != nil {
				return nil, e
			}
			buf.WriteString(a.Link)
		}
	}
	if cursor != cat.Total {
		return nil, errors.New("Размеры каталога FAW 4 не совпадают")
	}
	if buf.Len() > faw4CatalogueLimit {
		return nil, errors.New("Каталог слишком велик")
	}
	return buf.Bytes(), nil
}

func decodeFAW4Catalogue(raw []byte, blockSize uint32, encrypted bool) (*faw4Catalogue, error) {
	bad := errors.New("Повреждён каталог FAW 4")
	if len(raw) < 8 || len(raw) > faw4CatalogueLimit {
		return nil, bad
	}
	r := bytes.NewReader(raw)
	tag := make([]byte, 8)
	if _, e := io.ReadFull(r, tag); e != nil || !equalBytes(tag, faw4CatalogueMagic[:]) {
		return nil, bad
	}
	total, e := binary.ReadUvarint(r)
	if e != nil || total > maxTotal {
		return nil, bad
	}
	cat := &faw4Catalogue{Total: total}
	bc, e := binary.ReadUvarint(r)
	if e != nil {
		return nil, bad
	}
	expectedBlocks := (total + uint64(blockSize) - 1) / uint64(blockSize)
	if total == 0 {
		expectedBlocks = 0
	}
	if bc != expectedBlocks || bc > maxFiles {
		return nil, bad
	}
	cat.Blocks = make([]faw4Block, 0, int(bc))
	var blockBytes uint64
	overhead := uint64(0)
	if encrypted {
		overhead = 16
	}
	for i := uint64(0); i < bc; i++ {
		stored, e := binary.ReadUvarint(r)
		if e != nil {
			return nil, bad
		}
		rawSize, e := binary.ReadUvarint(r)
		if e != nil {
			return nil, bad
		}
		codec, e := r.ReadByte()
		if e != nil || codec > faw4CodecXZ {
			return nil, bad
		}
		expectedRaw := uint64(blockSize)
		if i+1 == bc {
			expectedRaw = total - (bc-1)*uint64(blockSize)
		}
		if rawSize == 0 || rawSize > uint64(blockSize) || rawSize != expectedRaw {
			return nil, bad
		}
		if codec == faw4CodecRaw {
			if stored != rawSize+overhead {
				return nil, bad
			}
		} else {
			if stored <= overhead || stored > rawSize+overhead {
				return nil, bad
			}
		}
		b := faw4Block{Stored: stored, Raw: rawSize, Codec: codec}
		if _, e = io.ReadFull(r, b.Hash[:]); e != nil {
			return nil, bad
		}
		if blockBytes > maxTotal+(1<<30)-stored {
			return nil, bad
		}
		blockBytes += stored
		cat.Blocks = append(cat.Blocks, b)
	}
	ec, e := binary.ReadUvarint(r)
	if e != nil || ec > maxFiles {
		return nil, bad
	}
	cat.Entries = make([]faw4Entry, 0, int(ec))
	guard := newNameGuard()
	var cursor uint64
	for i := uint64(0); i < ec; i++ {
		kind, e := r.ReadByte()
		if e != nil || kind < 1 || kind > 3 {
			return nil, bad
		}
		nl, e := binary.ReadUvarint(r)
		if e != nil || nl == 0 || nl > 3000 {
			return nil, bad
		}
		name := make([]byte, int(nl))
		if _, e = io.ReadFull(r, name); e != nil {
			return nil, bad
		}
		zz, e := binary.ReadUvarint(r)
		if e != nil {
			return nil, bad
		}
		stamp := int64(zz>>1) ^ -int64(zz&1)
		mv, e := binary.ReadUvarint(r)
		if e != nil || mv > 07777 {
			return nil, bad
		}
		a := faw4Entry{archiveEntry: archiveEntry{Name: string(name), Directory: kind == 1, Modified: stamp, DateKnown: true, Mode: uint32(mv)}}
		switch kind {
		case 1:
			a.SizeKnown = false
		case 2:
			sz, e := binary.ReadUvarint(r)
			if e != nil || sz > maxSingle || sz > total-cursor {
				return nil, bad
			}
			if _, e = io.ReadFull(r, a.Hash[:]); e != nil {
				return nil, bad
			}
			a.Size = sz
			a.SizeKnown = true
			a.Start = cursor
			cursor += sz
		case 3:
			tl, e := binary.ReadUvarint(r)
			if e != nil || tl == 0 || tl > 4096 {
				return nil, bad
			}
			tb := make([]byte, int(tl))
			if _, e = io.ReadFull(r, tb); e != nil {
				return nil, bad
			}
			if e := validateFAW4SymlinkTarget(string(name), string(tb)); e != nil {
				return nil, e
			}
			a.Symlink = true
			a.Link = string(tb)
			a.SizeKnown = false
		}
		if e := guard.validate(a.Name, a.Directory); e != nil {
			return nil, e
		}
		cat.Entries = append(cat.Entries, a)
	}
	if cursor != total || r.Len() != 0 {
		return nil, bad
	}
	return cat, nil
}

// ---- multi-volume input resolution ----

// faw4VolumeSuffix recognizes a trailing ".NNN" (at least three digits).
func faw4VolumeSuffix(p string) (base string, idx int, ok bool) {
	dot := strings.LastIndexByte(p, '.')
	if dot <= 0 || len(p)-dot-1 < 3 {
		return "", 0, false
	}
	digits := p[dot+1:]
	if len(digits) > 9 {
		return "", 0, false
	}
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return "", 0, false
		}
	}
	n := 0
	for i := 0; i < len(digits); i++ {
		if n > (1<<30)/10 {
			return "", 0, false
		}
		n = n*10 + int(digits[i]-'0')
		if n > 1<<30 {
			return "", 0, false
		}
	}
	return p[:dot], n, true
}

// faw4InputFiles resolves a logical archive path to its physical files.
// A base "name.faw" resolves to "name.faw.001..N" when the base itself does
// not exist but ".001" does; a ".001" path resolves to the whole volume set.
func faw4InputFiles(p string) []string {
	if base, idx, ok := faw4VolumeSuffix(p); ok && idx == 1 {
		if st, e := os.Lstat(p); e == nil && st.Mode().IsRegular() {
			if files := faw4CollectVolumes(base, p); len(files) > 0 {
				return files
			}
		}
	}
	if _, e := os.Lstat(p); e == nil {
		return []string{p}
	}
	if _, e := os.Lstat(p + ".001"); e == nil {
		if files := faw4CollectVolumes(p, p+".001"); len(files) > 0 {
			return files
		}
	}
	return []string{p}
}

func faw4CollectVolumes(base, first string) []string {
	out := make([]string, 0, 4)
	for i := 1; i <= faw4MaxVolumes; i++ {
		name := fmt.Sprintf("%s.%03d", base, i)
		if _, e := os.Lstat(name); e != nil {
			break
		}
		out = append(out, name)
	}
	if len(out) == 0 {
		out = append(out, first)
	}
	return out
}

func faw4FirstInputFile(p string) string {
	files := faw4InputFiles(p)
	if len(files) == 0 {
		return p
	}
	return files[0]
}

// faw4Source is a joined random-access view over one file or consecutive
// volume files.
type faw4Source struct {
	paths  []string
	files  []*os.File
	infos  []os.FileInfo
	starts []int64
	sizes  []int64
	total  int64
}

// faw4OpenRegular opens an existing regular file without following symbolic
// links, junctions or other reparse points; the opened descriptor must still
// refer to the same file seen by Lstat.
func faw4OpenRegular(path string, flag int) (*os.File, os.FileInfo, error) {
	lst, e := os.Lstat(path)
	if e != nil {
		return nil, nil, e
	}
	if !lst.Mode().IsRegular() || isLink(lst) || platformUnsafe(path, lst) {
		return nil, nil, errors.New("Неподдерживаемый файл FAW 4")
	}
	f, e := os.OpenFile(path, flag, 0)
	if e != nil {
		return nil, nil, e
	}
	st, e := f.Stat()
	if e != nil {
		f.Close()
		return nil, nil, e
	}
	if !st.Mode().IsRegular() || st.Size() != lst.Size() || !os.SameFile(lst, st) {
		f.Close()
		return nil, nil, errors.New("Неподдерживаемый файл FAW 4")
	}
	return f, st, nil
}

func openFAW4Source(p string) (*faw4Source, error) {
	paths := faw4InputFiles(p)
	if len(paths) > faw4MaxVolumes {
		return nil, errors.New("Слишком много томов FAW 4")
	}
	s := &faw4Source{paths: paths}
	fail := func(e error) (*faw4Source, error) {
		s.Close()
		return nil, e
	}
	var total int64
	for _, path := range paths {
		f, st, e := faw4OpenRegular(path, os.O_RDONLY)
		if e != nil {
			return fail(e)
		}
		if st.Size() < 0 {
			f.Close()
			return fail(errors.New("Неподдерживаемый том FAW 4"))
		}
		if total > int64(maxTotal)+(1<<30)-st.Size() {
			f.Close()
			return fail(errors.New("Слишком большой файл FAW 4"))
		}
		s.files = append(s.files, f)
		s.infos = append(s.infos, st)
		s.starts = append(s.starts, total)
		s.sizes = append(s.sizes, st.Size())
		total += st.Size()
	}
	s.total = total
	return s, nil
}

func (s *faw4Source) Size() int64 { return s.total }

// ensureUnchanged verifies that each volume still matches the regular-file
// snapshot accepted by openFAW4Source. Reads use the open descriptor, but a
// successful verification must not silently refer to a path replaced during
// the operation.
func (s *faw4Source) ensureUnchanged() error {
	changed := errors.New("Архив FAW 4 изменён во время операции")
	if s == nil || len(s.paths) != len(s.files) || len(s.files) != len(s.infos) || len(s.files) != len(s.sizes) {
		return changed
	}
	for i, f := range s.files {
		if f == nil || s.infos[i] == nil {
			return changed
		}
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() || st.Size() != s.sizes[i] ||
			!st.ModTime().Equal(s.infos[i].ModTime()) || !os.SameFile(s.infos[i], st) {
			return changed
		}
		lst, err := os.Lstat(s.paths[i])
		if err != nil || !lst.Mode().IsRegular() || isLink(lst) || platformUnsafe(s.paths[i], lst) ||
			lst.Size() != s.sizes[i] || !lst.ModTime().Equal(s.infos[i].ModTime()) || !os.SameFile(s.infos[i], lst) {
			return changed
		}
	}
	return nil
}

func (s *faw4Source) Close() error {
	var first error
	for _, f := range s.files {
		if e := f.Close(); e != nil && first == nil {
			first = e
		}
	}
	s.files = nil
	s.infos = nil
	return first
}

func (s *faw4Source) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errors.New("отрицательное смещение")
	}
	if len(p) == 0 {
		return 0, nil
	}
	// The overwhelmingly common case is a single archive file. Avoid a
	// binary search and the joined-volume loop on every block read.
	if len(s.files) == 1 {
		return s.files[0].ReadAt(p, off)
	}
	read := 0
	for len(p) > 0 {
		if off >= s.total {
			return read, io.EOF
		}
		i := sort.Search(len(s.starts), func(j int) bool { return s.starts[j]+s.sizes[j] > off })
		if i >= len(s.starts) {
			return read, io.EOF
		}
		local := off - s.starts[i]
		n := int64(len(p))
		if avail := s.sizes[i] - local; n > avail {
			n = avail
		}
		if n <= 0 {
			return read, io.EOF
		}
		k, e := s.files[i].ReadAt(p[:n], local)
		read += k
		off += int64(k)
		p = p[k:]
		if e != nil {
			if e == io.EOF && k == int(n) {
				continue
			}
			if e == io.EOF {
				return read, io.EOF
			}
			return read, e
		}
		if int64(k) < n {
			return read, io.EOF
		}
	}
	return read, nil
}

func faw4ReadFullAt(r io.ReaderAt, buf []byte, off int64) error {
	n, e := r.ReadAt(buf, off)
	if n == len(buf) {
		return nil
	}
	if e == nil || e == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return e
}

// faw4WriteFullAt rejects a successful short write. Trailers and recovery
// slices are valid only when every requested byte reaches the file.
func faw4WriteFullAt(w io.WriterAt, buf []byte, off int64) error {
	n, e := w.WriteAt(buf, off)
	if e != nil {
		return e
	}
	if n != len(buf) {
		return io.ErrShortWrite
	}
	return nil
}
