package faw5

import (
	"bytes"
	"engine/v2/internal/checksum"
	"errors"
	"io"
	"io/fs"
	"os"

	"engine/v2/internal/faweng"
	"engine/v2/internal/zstd"
)

// Archive is an opened FAW 5 archive. It is immutable and safe for concurrent
// reads until Close is called.
type Archive struct {
	ra          io.ReaderAt
	closer      io.Closer
	size        int64
	h           header
	entries     []Entry
	byName      map[string]int
	recs        []manifestRec
	refs        []uint32
	chunks      []chunkMeta
	payloadBase int64
	metaStart   int64
	metaLen     int
	hdrBytes    []byte
	cryptoBytes []byte
	metaPlain   []byte
	trailer     [TrailerSize]byte
	crypto      *cryptoContext
	closed      bool
	rawMeta     []byte
	recovery    *recoveryInfo
	recovered   bool
	volumeBase  string
	volumeParts int
	volumeSize  int64
}

func readAtExact(ra io.ReaderAt, off int64, buf []byte) error {
	if len(buf) == 0 {
		return nil
	}
	pos := 0
	for pos < len(buf) {
		n, err := ra.ReadAt(buf[pos:], off+int64(pos))
		if n > 0 {
			pos += n
		}
		if err != nil {
			if err == io.EOF && pos == len(buf) {
				return nil
			}
			if err == io.EOF {
				return ErrCorrupt
			}
			return err
		}
		if n == 0 {
			return ErrCorrupt
		}
	}
	return nil
}

func openArchive(ra io.ReaderAt, size int64, opts OpenOptions) (*Archive, error) {
	if ra == nil {
		return nil, errors.New("faw5: nil reader")
	}
	if size < HeaderSize+TrailerSize {
		return nil, ErrCorrupt
	}
	hdrBytes := make([]byte, HeaderSize)
	if err := readAtExact(ra, 0, hdrBytes); err != nil {
		return nil, err
	}
	h, err := parseHeader(hdrBytes, size)
	if err != nil {
		return nil, err
	}
	mainSize := size
	var recInfo *recoveryInfo
	if h.flags&flagRecovery != 0 {
		footer, ferr := parseFooterAt(ra, size)
		if ferr != nil {
			return nil, ferr
		}
		wantHdrLen := HeaderSize
		if h.flags&flagEncrypted != 0 {
			wantHdrLen += CryptoHeaderSize
		}
		if int(footer.hdrLen) != wantHdrLen {
			return nil, ErrCorrupt
		}
		mainSize = int64(footer.mainSize)
		h, err = parseHeader(hdrBytes, mainSize)
		if err != nil {
			return nil, err
		}
		if h.flags&flagRecovery == 0 {
			return nil, ErrCorrupt
		}
		recInfo, err = readRecoveryInfo(ra, size, footer)
		if err != nil {
			return nil, err
		}
	}
	var cryptoBytes []byte
	var cctx *cryptoContext
	payloadBase := int64(HeaderSize)
	if h.flags&flagEncrypted != 0 {
		cryptoBytes = make([]byte, CryptoHeaderSize)
		if err := readAtExact(ra, HeaderSize, cryptoBytes); err != nil {
			return nil, err
		}
		cctx, err = readCryptoHeader(cryptoBytes, opts.Password)
		if err != nil {
			return nil, err
		}
		cctx.keyed = h.flags&flagKeyedDedup != 0
		payloadBase += CryptoHeaderSize
	} else {
		cctx = &cryptoContext{}
	}
	metaStart := int64(h.indexOffset)
	rawMetaLen := mainSize - metaStart - TrailerSize
	if rawMetaLen < 0 || rawMetaLen > int64(int(^uint(0)>>1)) {
		return nil, ErrCorrupt
	}
	if h.flags&flagEncrypted != 0 && rawMetaLen < 16 {
		return nil, ErrCorrupt
	}
	rawMeta := make([]byte, int(rawMetaLen))
	if err := readAtExact(ra, metaStart, rawMeta); err != nil {
		return nil, err
	}
	trailer := make([]byte, TrailerSize)
	if err := readAtExact(ra, mainSize-TrailerSize, trailer); err != nil {
		return nil, err
	}
	hasher := checksum.NewSHA256()
	hasher.Write(hdrBytes)
	if h.flags&flagEncrypted != 0 {
		hasher.Write(cryptoBytes)
	}
	hasher.Write(rawMeta)
	sum := hasher.Sum(nil)
	if !ctEqual(sum, trailer) {
		return nil, ErrCorrupt
	}
	if recInfo != nil {
		recoveryStart := int64(recInfo.footer.mainSize)
		dupHdr := make([]byte, int(recInfo.footer.hdrLen))
		if err := readAtExact(ra, recoveryStart, dupHdr); err != nil {
			return nil, err
		}
		wantHdr := hdrBytes
		if h.flags&flagEncrypted != 0 {
			wantHdr = append(append([]byte(nil), hdrBytes...), cryptoBytes...)
		}
		if len(wantHdr) != len(dupHdr) || !bytes.Equal(wantHdr, dupHdr) {
			return nil, ErrCorrupt
		}
		dupMeta := make([]byte, len(rawMeta))
		if err := readAtExact(ra, recoveryStart+int64(recInfo.footer.dupMetaOff), dupMeta); err != nil {
			return nil, err
		}
		if !bytes.Equal(dupMeta, rawMeta) {
			return nil, ErrCorrupt
		}
	}
	var plainMeta []byte
	if h.flags&flagEncrypted != 0 {
		plainMeta, err = cctx.openMetadata(rawMeta)
		if err != nil {
			return nil, err
		}
	} else {
		plainMeta = rawMeta
	}
	entries, recs, refs, chunks, err := parseMetadata(plainMeta, h.fileCount, h.chunkCount)
	if err != nil {
		return nil, err
	}
	if err := validateLayout(h, entries, recs, refs, chunks, mainSize); err != nil {
		return nil, err
	}
	a := &Archive{
		ra:          ra,
		size:        size,
		h:           h,
		entries:     entries,
		byName:      make(map[string]int, len(entries)),
		recs:        recs,
		refs:        refs,
		chunks:      chunks,
		payloadBase: payloadBase,
		metaStart:   metaStart,
		metaLen:     int(rawMetaLen),
		hdrBytes:    hdrBytes,
		cryptoBytes: cryptoBytes,
		metaPlain:   append([]byte(nil), plainMeta...),
		crypto:      cctx,
	}
	a.rawMeta = append([]byte(nil), rawMeta...)
	a.recovery = recInfo
	copy(a.trailer[:], trailer)
	for i := range entries {
		a.byName[entries[i].Name] = i
	}
	return a, nil
}

// Open opens the FAW 5 archive at path. A path ending in .001, or a base path
// whose .001 part exists, opens the multi-volume set transparently.
func Open(path string, opts OpenOptions) (*Archive, error) {
	if _, ok := parseVolumeFirst(path); ok {
		return openVolumeSet(path, opts)
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		first := volumePartName(path, 1)
		if _, serr := os.Stat(first); serr == nil {
			return openVolumeSet(first, opts)
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("faw5: not a regular file")
	}
	a, err := openArchive(f, info.Size(), opts)
	if err != nil {
		f.Close()
		return nil, err
	}
	a.closer = f
	return a, nil
}

// OpenReaderAt opens a FAW 5 archive from a random-access reader.
func OpenReaderAt(ra io.ReaderAt, size int64, opts OpenOptions) (*Archive, error) {
	return openArchive(ra, size, opts)
}

// Entries returns a copy of the archive entries.
func (a *Archive) Entries() []Entry {
	if a == nil {
		return nil
	}
	out := make([]Entry, len(a.entries))
	copy(out, a.entries)
	return out
}

// Entry looks up an entry by exact archive name.
func (a *Archive) Entry(name string) (Entry, bool) {
	if a == nil {
		return Entry{}, false
	}
	i, ok := a.byName[name]
	if !ok {
		return Entry{}, false
	}
	return a.entries[i], true
}

// Stats returns archive counters derived from the opened catalogue.
func (a *Archive) Stats() Stats {
	if a == nil {
		return Stats{}
	}
	var st Stats
	st.RawBytes = a.h.rawBytes
	st.UniqueBytes = a.h.uniqueBytes
	st.UniqueChunks = len(a.chunks)
	st.StoredBytes = a.h.storedBytes
	if st.RawBytes >= st.UniqueBytes {
		st.DedupSaved = st.RawBytes - st.UniqueBytes
	}
	for i := range a.entries {
		if a.entries[i].IsDir {
			st.Dirs++
		} else {
			st.Files++
		}
	}
	return st
}

// Close closes the underlying file for archives from Open. It is idempotent.
func (a *Archive) Close() error {
	if a == nil {
		return nil
	}
	if a.closed {
		return nil
	}
	a.closed = true
	if a.closer != nil {
		return a.closer.Close()
	}
	return nil
}

func decodeChunkData(codec uint8, rawLen int, data []byte) (out []byte, err error) {
	defer func() {
		if recover() != nil {
			out = nil
			err = ErrCorrupt
		}
	}()
	switch codec {
	case chunkStore:
		if len(data) != rawLen {
			return nil, ErrCorrupt
		}
		return append([]byte(nil), data...), nil
	case chunkFE1:
		out, err = faweng.DecodeBlock(rawLen, data)
		if err != nil {
			return nil, ErrCorrupt
		}
		return out, nil
	case chunkZstd:
		if rawLen <= 0 {
			return nil, ErrCorrupt
		}
		out, err = zstd.DecodeAll(data, make([]byte, 0, rawLen), zstd.DecodeOptions{
			MaxMemory: uint64(rawLen),
		})
		if err != nil || len(out) != rawLen {
			return nil, ErrCorrupt
		}
		return out, nil
	default:
		return nil, ErrCorrupt
	}
}

func (a *Archive) loadChunk(index int) ([]byte, error) {
	return a.loadChunkInto(index, nil)
}

func (a *Archive) loadChunkInto(index int, scratch []byte) ([]byte, error) {
	if index < 0 || index >= len(a.chunks) {
		return nil, ErrCorrupt
	}
	c := &a.chunks[index]
	if a.payloadBase+int64(c.offset) < a.payloadBase || a.payloadBase+int64(c.offset)+int64(c.storedLen) > a.metaStart {
		return nil, ErrCorrupt
	}
	if a.h.flags&flagEncrypted == 0 && c.codec == chunkStore {
		if c.storedLen != c.rawLen {
			return nil, ErrCorrupt
		}
		var raw []byte
		if cap(scratch) >= int(c.rawLen) {
			raw = scratch[:c.rawLen]
		} else {
			raw = make([]byte, c.rawLen)
		}
		if err := readAtExact(a.ra, a.payloadBase+int64(c.offset), raw); err != nil {
			return nil, err
		}
		h := a.crypto.hashChunk(raw)
		if !ctEqual(h[:], c.hash[:]) {
			return nil, ErrCorrupt
		}
		return raw, nil
	}
	stored := make([]byte, c.storedLen)
	if err := readAtExact(a.ra, a.payloadBase+int64(c.offset), stored); err != nil {
		return nil, err
	}
	payload := stored
	if a.h.flags&flagEncrypted != 0 {
		var err error
		payload, err = a.crypto.openChunk(uint32(index), stored)
		if err != nil {
			return nil, err
		}
	}
	raw, err := decodeChunkData(c.codec, int(c.rawLen), payload)
	if err != nil {
		return nil, err
	}
	if uint64(len(raw)) != uint64(c.rawLen) {
		return nil, ErrCorrupt
	}
	h := a.crypto.hashChunk(raw)
	if !ctEqual(h[:], c.hash[:]) {
		return nil, ErrCorrupt
	}
	return raw, nil
}

type entryReader struct {
	a       *Archive
	refs    []uint32
	total   uint64
	buf     []byte
	scratch []byte
	off     int
	closed  bool
	started bool
}

func (r *entryReader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, fs.ErrClosed
	}
	if len(p) == 0 {
		return 0, nil
	}
	if r.total == 0 {
		return 0, io.EOF
	}
	for r.off >= len(r.buf) {
		if len(r.refs) == 0 {
			return 0, ErrCorrupt
		}
		idx := r.refs[0]
		r.refs = r.refs[1:]
		raw, err := r.a.loadChunkInto(int(idx), r.scratch)
		if err != nil {
			return 0, err
		}
		if uint64(len(raw)) > r.total {
			return 0, ErrCorrupt
		}
		r.buf = raw
		r.scratch = raw[:0]
		r.off = 0
		r.started = true
	}
	n := copy(p, r.buf[r.off:])
	r.off += n
	r.total -= uint64(n)
	return n, nil
}

func (r *entryReader) Close() error {
	r.closed = true
	r.buf = nil
	r.refs = nil
	return nil
}

// Open returns a streaming reader for the named file entry.
func (a *Archive) Open(name string) (io.ReadCloser, error) {
	if a == nil || a.closed {
		return nil, fs.ErrClosed
	}
	i, ok := a.byName[name]
	if !ok {
		return nil, ErrNotFound
	}
	e := &a.entries[i]
	if e.IsDir {
		return nil, errors.New("faw5: entry is a directory")
	}
	r := &a.recs[i]
	if uint64(r.firstChunk)+uint64(r.chunkCount) > uint64(len(a.refs)) {
		return nil, ErrCorrupt
	}
	refs := make([]uint32, r.chunkCount)
	copy(refs, a.refs[int(r.firstChunk):int(r.firstChunk)+int(r.chunkCount)])
	return &entryReader{a: a, refs: refs, total: e.Size}, nil
}
