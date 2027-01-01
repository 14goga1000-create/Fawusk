// Package rar implements a pure Go decoder for RAR archives. It reads
// RAR 1.5-4.x (RAR3 container) and RAR 5.x archives, including stored and
// compressed entries, solid archives, multi-volume sets and CRC verification.
// Encrypted archives and entries are detected and reported as errors; no
// password decryption is performed.
package rar

import (
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"time"
)

// Options configures a Reader.
type Options struct {
	// MaxDictionarySize limits the decompression window size in bytes.
	// 0 selects the default of 1 GiB.
	MaxDictionarySize uint32
	// BufferSize is the size of the read buffer for volume data.
	// 0 selects the default.
	BufferSize int
	// Password enables read-only decryption of RAR5 AES-256 encrypted files.
	Password string
}

// LinkType classifies filesystem links stored as archive entries.
type LinkType int

const (
	LinkNone LinkType = iota
	LinkSymlink
	LinkHardlink
	LinkJunction
	LinkOther
)

// FileHeader describes one archive entry.
type FileHeader struct {
	Name             string
	IsDir            bool
	UnPackedSize     int64 // 0 when UnKnownSize is set
	UnKnownSize      bool
	ModificationTime time.Time // zero if unknown
	Encrypted        bool
	LinkType         LinkType
	UnixMode         os.FileMode // 0 if not available
}

// Sentinel errors. Callers can test them with errors.Is.
var (
	ErrArchiveEncrypted      = errors.New("rar: archive headers are encrypted, password required")
	ErrArchivedFileEncrypted = errors.New("rar: archived file is encrypted, password required")
	ErrBadPassword           = errors.New("rar: bad password")
	ErrWrongPassword         = ErrBadPassword
	ErrCorruptEncryptData    = errors.New("rar: corrupt encryption data")
	ErrNotFirstVolume        = errors.New("rar: not the first volume of a multi-volume archive")
	ErrUnsupported           = errors.New("rar: unsupported compression variant")
	ErrBadHeaderCRC          = errors.New("rar: bad header CRC")
	ErrCorruptHeader         = errors.New("rar: corrupt header")
	ErrCorruptData           = errors.New("rar: corrupt compressed data")
	ErrBadChecksum           = errors.New("rar: bad file checksum")
	ErrDictionaryTooLarge    = errors.New("rar: dictionary too large")
	ErrNoSignature           = errors.New("rar: RAR signature not found")
	ErrMultiVolume           = errors.New("rar: multi-volume archive requires OpenReader")
	ErrInvalidFileBlock      = errors.New("rar: invalid file block")
	ErrTooManyFilters        = errors.New("rar: too many queued filters")
	ErrInvalidFilter         = errors.New("rar: invalid filter")
	ErrShortData             = errors.New("rar: data ended before expected size")
	ErrBadVolumeNumber       = errors.New("rar: bad volume number")
	ErrClosed                = errors.New("rar: reader is closed")
)

const (
	defaultMaxDict = 1 << 30
	defaultBufSize = 64 << 10
	maxBufSize     = 16 << 20
	maxSFXSize     = 0x100000
	maxHeaderSize5 = 0x200000
	maxPathLen     = 0x10000
	decUnknown     = 0
	dec15          = 15
	dec20          = 20
	dec29          = 29
	dec50          = 50
	dec70          = 70
)

// Internal control-flow errors shared by the archive parsers.
var (
	errNeedNextVol  = errors.New("rar: need next volume")
	errVolEOF       = errors.New("rar: volume end without end block")
	errEndBlock     = errors.New("rar: end of block")
	errEndFile      = errors.New("rar: end of file")
	errEndBlockFile = errors.New("rar: end of block and file")
)

const maxInt = int(^uint(0) >> 1)

type blockHeader struct {
	name         string
	first        bool
	last         bool
	isDir        bool
	encrypted    bool
	solid        bool
	arcSolid     bool
	hasCrypt     bool
	cryptFlags   byte
	kdfCount     byte
	salt         [16]byte
	iv           [16]byte
	check        [12]byte
	hasCheck     bool
	hasCRC       bool
	crc          uint32
	packedSize   int64
	unpackedSize int64
	unknownSize  bool
	method       uint8
	decVer       int
	winSize      int64
	modTime      time.Time
	hostOS       byte
	attr         uint32
	linkType     LinkType
	linkTarget   string
	unixMode     os.FileMode
	errs         []error
}

type archiveParser interface {
	initVolume(v *volReader, volNum int) (int, error)
	nextBlock(v *volReader) (*blockHeader, error)
	useOldNaming() bool
	isSolid() bool
}

func (a *archive3) isSolid() bool { return a.solid }
func (a *archive5) isSolid() bool { return a.solid }

func mapReadErr(err error) error {
	if err == io.ErrUnexpectedEOF || err == io.EOF {
		return fmt.Errorf("%w: unexpected end of data", ErrCorruptHeader)
	}
	return err
}

// Reader provides sequential access to the entries of a RAR archive. It
// implements io.Reader for the current entry's uncompressed data.
type Reader struct {
	opt    Options
	v      *volReader
	parser archiveParser
	vols   *volumeSet

	solid      bool
	volNum     int
	pending    *blockHeader
	pendingEOF bool
	sawEntry   bool
	done       bool
	closed     bool
	fatal      error

	firstBlock *blockHeader
	curBlock   *blockHeader
	packed     *packedReader
	cur        *entryReader
	active     bool
	wnd        *decodeWnd
}

// NewReader returns a streaming Reader for a single-volume RAR archive read
// from r. Multi-volume archives require OpenReader.
func NewReader(r io.Reader, opts Options) (*Reader, error) {
	if r == nil {
		return nil, errors.New("rar: nil reader")
	}
	return newRarReader(r, -1, nil, opts)
}

// ReadCloser wraps a Reader opened from disk. Close releases all volume files.
type ReadCloser struct {
	*Reader
}

func (rc *ReadCloser) Close() error {
	if rc == nil || rc.Reader == nil {
		return nil
	}
	return rc.Reader.Close()
}

// OpenReader opens the first volume of the RAR archive at path. Subsequent
// volumes are opened automatically as needed following the archive's volume
// naming scheme.
func OpenReader(path string, opts Options) (*ReadCloser, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	size := int64(-1)
	if fi, statErr := f.Stat(); statErr == nil && fi.Mode().IsRegular() {
		size = fi.Size()
	}
	vs := newVolumeSet(path)
	vs.add(f)
	rd, err := newRarReader(f, size, vs, opts)
	if err != nil {
		_ = vs.closeAll()
		return nil, err
	}
	return &ReadCloser{Reader: rd}, nil
}

func normalizeOptions(opts Options) Options {
	if opts.MaxDictionarySize == 0 {
		opts.MaxDictionarySize = defaultMaxDict
	}
	if opts.BufferSize <= 0 {
		opts.BufferSize = defaultBufSize
	}
	if opts.BufferSize < 32 {
		opts.BufferSize = 32
	}
	if opts.BufferSize > maxBufSize {
		opts.BufferSize = maxBufSize
	}
	return opts
}

func newRarReader(src io.Reader, size int64, vs *volumeSet, opts Options) (*Reader, error) {
	opts = normalizeOptions(opts)
	v := newVolReader(src, opts.BufferSize, size)
	ver, err := v.scanSignature()
	if err != nil {
		return nil, err
	}
	v.ver = ver
	r := &Reader{opt: opts, v: v, vols: vs}
	switch ver {
	case 0:
		r.parser = &archive3{}
	case 1:
		r.parser = &archive5{}
		if a5, ok := r.parser.(*archive5); ok {
			a5.password = r.opt.Password
		}
	default:
		return nil, ErrNoSignature
	}
	if vs != nil {
		vs.old = r.parser.useOldNaming()
	}
	if err := r.initVolume(0); err != nil {
		return nil, err
	}
	h, err := r.nextRawBlock()
	if err != nil {
		if err == io.EOF {
			r.pendingEOF = true
			return r, nil
		}
		return nil, err
	}
	if !h.first {
		return nil, ErrNotFirstVolume
	}
	r.pending = h
	return r, nil
}

func (r *Reader) initVolume(volNum int) error {
	vn, err := r.parser.initVolume(r.v, volNum)
	if err != nil {
		return err
	}
	if vn >= 0 && vn != volNum {
		if volNum == 0 {
			return ErrNotFirstVolume
		}
		return fmt.Errorf("%w: volume number %d, expected %d", ErrBadVolumeNumber, vn+1, volNum+1)
	}
	r.solid = r.parser.isSolid()
	return nil
}

func (r *Reader) openNextVolume() error {
	if r.vols == nil {
		return ErrMultiVolume
	}
	f, size, err := r.vols.openNext()
	if err != nil {
		return err
	}
	oldVer := r.v.ver
	ver, err := r.v.attach(f, size)
	if err != nil {
		if err == ErrNoSignature {
			return fmt.Errorf("%w: next volume has no RAR signature", ErrCorruptHeader)
		}
		return err
	}
	if ver != oldVer {
		return fmt.Errorf("%w: volume format mismatch", ErrCorruptHeader)
	}
	r.volNum++
	if err := r.initVolume(r.volNum); err != nil {
		return err
	}
	return nil
}

// nextRawBlock returns the next physical archive block (file part or file).
// Volume boundaries declared by the archive are followed when a volumeSet is
// attached; otherwise they surface as ErrMultiVolume.
func (r *Reader) nextRawBlock() (*blockHeader, error) {
	if r.pending != nil {
		h := r.pending
		r.pending = nil
		r.v.blockLeft = h.packedSize
		return h, nil
	}
	if r.pendingEOF {
		return nil, io.EOF
	}
	for {
		h, err := r.parser.nextBlock(r.v)
		if err == nil {
			r.v.blockLeft = h.packedSize
			return h, nil
		}
		switch err {
		case errNeedNextVol:
			if r.vols == nil {
				return nil, ErrMultiVolume
			}
			if oerr := r.openNextVolume(); oerr != nil {
				return nil, oerr
			}
			continue
		case errVolEOF:
			if r.vols == nil {
				return nil, io.EOF
			}
			if oerr := r.openNextVolume(); oerr != nil {
				if errors.Is(oerr, os.ErrNotExist) {
					return nil, io.EOF
				}
				return nil, oerr
			}
			continue
		default:
			return nil, err
		}
	}
}

// packedReader reads the packed bytes of the current logical file across all
// of its continuation blocks.
type packedReader struct {
	rd *Reader
}

func (p *packedReader) nextBlock() error {
	cur := p.rd.curBlock
	if cur == nil || cur.last {
		return io.EOF
	}
	h, err := p.rd.nextRawBlock()
	if err != nil {
		if err == io.EOF {
			return fmt.Errorf("%w: file has no continuation block", ErrShortData)
		}
		return err
	}
	if h.first || h.name != cur.name {
		return ErrInvalidFileBlock
	}
	p.rd.curBlock = h
	// In RAR5 archives the CRC32 of a split file is stored in its final
	// block; earlier blocks may carry a partial checksum.
	if h.hasCRC && p.rd.cur != nil && p.rd.cur.checkCRC {
		p.rd.cur.wantCRC = h.crc
	}
	return nil
}

func (p *packedReader) Read(b []byte) (int, error) {
	for {
		if p.rd.v.blockLeft == 0 {
			if err := p.nextBlock(); err != nil {
				return 0, err
			}
		}
		n, err := p.rd.v.readData(b)
		if n > 0 || err != io.EOF {
			return n, err
		}
	}
}

func (p *packedReader) ReadByte() (byte, error) {
	for {
		if p.rd.v.blockLeft == 0 {
			if err := p.nextBlock(); err != nil {
				return 0, err
			}
		}
		c, err := p.rd.v.readDataByte()
		if err == nil {
			return c, nil
		}
		if err != io.EOF {
			return 0, err
		}
	}
}

// entryReader yields uncompressed bytes of the current entry, verifies its
// CRC and reports deferred header errors.
type entryReader struct {
	src       io.Reader
	limited   bool
	remaining int64
	checkCRC  bool
	useMAC    bool
	macKey    [32]byte
	wantCRC   uint32
	crc       hash.Hash32
	isDir     bool
	encrypted bool
	headerErr error
	err       error
	done      bool
}

func (e *entryReader) finish() {
	e.done = true
	if e.checkCRC {
		got := e.crc.Sum32()
		if e.useMAC {
			got = rar5MAC(e.macKey, got)
		}
		if got != e.wantCRC {
			e.err = ErrBadChecksum
			return
		}
	}
	e.err = io.EOF
}

func (e *entryReader) Read(p []byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	if e.done {
		return 0, io.EOF
	}
	if e.headerErr != nil {
		e.err = e.headerErr
		return 0, e.err
	}
	if e.encrypted {
		e.err = ErrArchivedFileEncrypted
		return 0, e.err
	}
	if e.isDir {
		e.done = true
		e.err = io.EOF
		return 0, io.EOF
	}
	if e.limited && e.remaining <= 0 {
		e.finish()
		return 0, e.err
	}
	if len(p) == 0 {
		return 0, nil
	}
	buf := p
	if e.limited && int64(len(buf)) > e.remaining {
		buf = buf[:e.remaining]
	}
	n, err := e.src.Read(buf)
	if n > 0 {
		if e.checkCRC {
			e.crc.Write(buf[:n])
		}
		if e.limited {
			e.remaining -= int64(n)
		}
	}
	if e.limited && e.remaining == 0 {
		// The advertised size has been reached; the checksum decides whether
		// the entry is valid.
		e.finish()
		if n > 0 {
			return n, nil
		}
		return 0, e.err
	}
	if err == io.EOF {
		if e.limited {
			e.err = ErrShortData
		} else {
			e.finish()
		}
		if n > 0 {
			return n, nil
		}
		return 0, e.err
	}
	if err != nil {
		e.err = err
		return n, err
	}
	return n, nil
}

func headerToPublic(h *blockHeader) *FileHeader {
	fh := &FileHeader{
		Name:             h.name,
		IsDir:            h.isDir,
		UnKnownSize:      h.unknownSize,
		ModificationTime: h.modTime,
		Encrypted:        h.encrypted,
		LinkType:         h.linkType,
		UnixMode:         h.unixMode,
	}
	if !h.unknownSize && h.unpackedSize > 0 {
		fh.UnPackedSize = h.unpackedSize
	}
	return fh
}

func (r *Reader) startEntry(h *blockHeader) error {
	e := &entryReader{
		isDir:     h.isDir,
		encrypted: h.encrypted,
		checkCRC:  h.hasCRC,
		wantCRC:   h.crc,
	}
	if h.hasCRC {
		e.crc = crc32.NewIEEE()
	}
	if len(h.errs) > 0 {
		e.headerErr = h.errs[0]
	}
	r.cur = e
	r.active = true
	if h.isDir {
		return nil
	}
	if e.headerErr != nil {
		return nil
	}
	var src io.Reader = r.packed
	var byteSrc byteSource = r.packed
	if h.encrypted {
		if !h.hasCrypt || r.opt.Password == "" {
			return nil
		}
		key, hashKey, wantCheck, err := rar5DeriveKey(r.opt.Password, h.salt[:], int(h.kdfCount))
		if err != nil {
			return err
		}
		if h.hasCheck && !ctEqualBytes(wantCheck[:], h.check[:8]) {
			return ErrWrongPassword
		}
		if h.cryptFlags&0x2 != 0 {
			e.useMAC = true
			e.macKey = hashKey
		}
		e.encrypted = false
		dec := newCBCDecryptReader(r.packed, key, h.iv)
		src = dec
		byteSrc = dec
	}
	if h.method != 0 {
		win := h.winSize
		if !h.solid && !h.unknownSize && win > h.unpackedSize {
			win = h.unpackedSize
		}
		if win > int64(r.opt.MaxDictionarySize) || win > int64(maxInt) {
			return ErrDictionaryTooLarge
		}
		if r.wnd == nil {
			r.wnd = &decodeWnd{}
		}
		p := &decParams{
			src:          byteSrc,
			ver:          h.decVer,
			winSize:      int(win),
			reset:        !h.solid,
			arcSolid:     r.solid,
			packedSize:   h.packedSize,
			unpackedSize: h.unpackedSize,
		}
		if err := r.wnd.init(p); err != nil {
			return err
		}
		src = r.wnd
	}
	e.src = src
	e.remaining = h.unpackedSize
	e.limited = !h.unknownSize && h.unpackedSize >= 0
	return nil
}

// finishEntry drains or skips the current entry so that the reader is
// positioned at the next file block.
func (r *Reader) finishEntry() error {
	e := r.cur
	if e == nil {
		r.active = false
		return r.skipFileData()
	}
	if r.solid && !e.isDir && !e.encrypted && e.headerErr == nil && e.src != nil {
		// r.cur must stay set while draining so that block transitions can
		// update the expected checksum of a split file.
		if _, err := io.Copy(io.Discard, e); err != nil {
			r.cur = nil
			r.active = false
			return err
		}
	}
	r.cur = nil
	r.active = false
	return r.skipFileData()
}

func (r *Reader) skipFileData() error {
	first := r.firstBlock
	r.firstBlock = nil
	for r.curBlock != nil {
		if err := r.v.skipBlock(); err != nil {
			r.curBlock = nil
			r.packed = nil
			return mapReadErr(err)
		}
		if r.curBlock.last {
			break
		}
		h, err := r.nextRawBlock()
		if err != nil {
			r.curBlock = nil
			r.packed = nil
			if err == io.EOF {
				return fmt.Errorf("%w: file has no continuation block", ErrShortData)
			}
			return err
		}
		if first != nil && (h.first || h.name != first.name) {
			r.curBlock = nil
			r.packed = nil
			return ErrInvalidFileBlock
		}
		r.curBlock = h
	}
	r.curBlock = nil
	r.packed = nil
	return nil
}

// Next advances to the next archive entry. It returns io.EOF when the archive
// is exhausted. Any unread data of the previous entry is skipped (or decoded
// and discarded for solid archives).
func (r *Reader) Next() (*FileHeader, error) {
	if r.closed {
		return nil, ErrClosed
	}
	if r.fatal != nil {
		return nil, r.fatal
	}
	if r.done {
		return nil, io.EOF
	}
	if r.active {
		if err := r.finishEntry(); err != nil {
			r.fatal = err
			return nil, err
		}
	}
	h, err := r.nextRawBlock()
	if err != nil {
		if err == io.EOF {
			r.done = true
			return nil, io.EOF
		}
		r.fatal = err
		return nil, err
	}
	if !h.first {
		err = ErrNotFirstVolume
		if r.sawEntry {
			err = ErrInvalidFileBlock
		}
		r.fatal = err
		return nil, err
	}
	r.sawEntry = true
	r.firstBlock = h
	r.curBlock = h
	r.packed = &packedReader{rd: r}
	if err := r.startEntry(h); err != nil {
		r.fatal = err
		r.cur = nil
		r.active = false
		return nil, err
	}
	return headerToPublic(h), nil
}

// Read reads uncompressed data of the current entry. It returns io.EOF at the
// end of the entry after verifying the stored checksum.
func (r *Reader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, ErrClosed
	}
	if r.cur == nil {
		if r.fatal != nil {
			return 0, r.fatal
		}
		return 0, io.EOF
	}
	return r.cur.Read(p)
}

// Close releases resources held by the reader. For readers created with
// OpenReader this closes every volume file that was opened. It does not close
// the io.Reader passed to NewReader.
func (r *Reader) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	r.active = false
	r.cur = nil
	if r.vols != nil {
		return r.vols.closeAll()
	}
	return nil
}
