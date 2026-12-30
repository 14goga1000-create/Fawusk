package faw5

import (
	"encoding/binary"
	"os"
	"time"

	"engine/v2/internal/safepath"
)

const (
	flagEncrypted  = 1 << 0
	flagKeyedDedup = 1 << 1
	flagRecovery   = 1 << 2
	maxCount       = 10_000_000
	maxRefs        = 50_000_000
	maxChunkMax    = 16 << 20
)

type header struct {
	flags       uint8
	codec       Codec
	level       Level
	chunkMin    uint32
	chunkAvg    uint32
	chunkMax    uint32
	fileCount   uint32
	chunkCount  uint32
	rawBytes    uint64
	uniqueBytes uint64
	storedBytes uint64
	indexOffset uint64
}

type manifestRec struct {
	name       string
	isDir      bool
	mode       os.FileMode
	mtimeSec   int64
	mtimeNsec  uint32
	size       uint64
	firstChunk uint32
	chunkCount uint32
}

type chunkMeta struct {
	hash      [32]byte
	offset    uint64
	storedLen uint32
	rawLen    uint32
	codec     uint8
}

const (
	chunkStore uint8 = 0
	chunkFE1   uint8 = 1
	chunkZstd  uint8 = 2
)

func putHeader(dst []byte, h header) {
	copy(dst[0:8], magic[:])
	dst[8] = Version
	dst[9] = h.flags
	dst[10] = byte(h.codec)
	dst[11] = byte(h.level)
	binary.LittleEndian.PutUint32(dst[12:], h.chunkMin)
	binary.LittleEndian.PutUint32(dst[16:], h.chunkAvg)
	binary.LittleEndian.PutUint32(dst[20:], h.chunkMax)
	binary.LittleEndian.PutUint32(dst[24:], h.fileCount)
	binary.LittleEndian.PutUint32(dst[28:], h.chunkCount)
	binary.LittleEndian.PutUint64(dst[32:], h.rawBytes)
	binary.LittleEndian.PutUint64(dst[40:], h.uniqueBytes)
	binary.LittleEndian.PutUint64(dst[48:], h.storedBytes)
	binary.LittleEndian.PutUint64(dst[56:], h.indexOffset)
}

func parseHeader(b []byte, size int64) (header, error) {
	var h header
	if len(b) != HeaderSize || string(b[0:8]) != string(magic[:]) || b[8] != Version {
		return h, ErrCorrupt
	}
	if b[9]&^(flagEncrypted|flagKeyedDedup|flagRecovery) != 0 {
		return h, ErrCorrupt
	}
	if b[9]&flagKeyedDedup != 0 && b[9]&flagEncrypted == 0 {
		return h, ErrCorrupt
	}
	h.flags = b[9]
	h.codec = Codec(b[10])
	h.level = Level(b[11])
	if h.codec > CodecStore || h.level < LevelFast || h.level > LevelBest {
		return h, ErrCorrupt
	}
	h.chunkMin = binary.LittleEndian.Uint32(b[12:])
	h.chunkAvg = binary.LittleEndian.Uint32(b[16:])
	h.chunkMax = binary.LittleEndian.Uint32(b[20:])
	h.fileCount = binary.LittleEndian.Uint32(b[24:])
	h.chunkCount = binary.LittleEndian.Uint32(b[28:])
	if h.chunkMin == 0 || h.chunkMin > h.chunkAvg || h.chunkAvg > h.chunkMax || h.chunkMax > maxChunkMax {
		return h, ErrCorrupt
	}
	if h.fileCount > maxCount || h.chunkCount > maxCount {
		return h, ErrCorrupt
	}
	h.rawBytes = binary.LittleEndian.Uint64(b[32:])
	h.uniqueBytes = binary.LittleEndian.Uint64(b[40:])
	h.storedBytes = binary.LittleEndian.Uint64(b[48:])
	h.indexOffset = binary.LittleEndian.Uint64(b[56:])
	if h.uniqueBytes > h.rawBytes {
		return h, ErrCorrupt
	}
	payloadStart := uint64(HeaderSize)
	if h.flags&flagEncrypted != 0 {
		payloadStart += CryptoHeaderSize
	}
	if uint64(size) < payloadStart || h.indexOffset < payloadStart || h.indexOffset > uint64(size) || uint64(size)-h.indexOffset < TrailerSize {
		return h, ErrCorrupt
	}
	if h.indexOffset-payloadStart != h.storedBytes {
		return h, ErrCorrupt
	}
	metaBytes := uint64(size) - h.indexOffset - TrailerSize
	if metaBytes > uint64(maxCount)*(36+ChunkEntrySize+4)+uint64(maxCount)*ChunkEntrySize {
		return h, ErrCorrupt
	}
	if h.flags&flagEncrypted != 0 && metaBytes < 16 {
		return h, ErrCorrupt
	}
	return h, nil
}

func encodeManifest(recs []manifestRec) []byte {
	n := 0
	for i := range recs {
		n += 2 + len(recs[i].name) + 33
	}
	out := make([]byte, 0, n)
	var tmp [8]byte
	for i := range recs {
		r := &recs[i]
		binary.LittleEndian.PutUint16(tmp[:2], uint16(len(r.name)))
		out = append(out, tmp[0], tmp[1])
		out = append(out, r.name...)
		if r.isDir {
			out = append(out, 1)
		} else {
			out = append(out, 0)
		}
		binary.LittleEndian.PutUint32(tmp[:4], uint32(r.mode))
		out = append(out, tmp[0:4]...)
		binary.LittleEndian.PutUint64(tmp[:8], uint64(r.mtimeSec))
		out = append(out, tmp[0:8]...)
		binary.LittleEndian.PutUint32(tmp[:4], r.mtimeNsec)
		out = append(out, tmp[0:4]...)
		binary.LittleEndian.PutUint64(tmp[:8], r.size)
		out = append(out, tmp[0:8]...)
		binary.LittleEndian.PutUint32(tmp[:4], r.firstChunk)
		out = append(out, tmp[0:4]...)
		binary.LittleEndian.PutUint32(tmp[:4], r.chunkCount)
		out = append(out, tmp[0:4]...)
	}
	return out
}

func encodeRefs(refs []uint32) []byte {
	out := make([]byte, len(refs)*4)
	for i, v := range refs {
		binary.LittleEndian.PutUint32(out[i*4:], v)
	}
	return out
}

func encodeChunks(chunks []chunkMeta) []byte {
	out := make([]byte, len(chunks)*ChunkEntrySize)
	for i := range chunks {
		b := out[i*ChunkEntrySize:]
		c := &chunks[i]
		copy(b[0:32], c.hash[:])
		binary.LittleEndian.PutUint64(b[32:], c.offset)
		binary.LittleEndian.PutUint32(b[40:], c.storedLen)
		binary.LittleEndian.PutUint32(b[44:], c.rawLen)
		b[48] = c.codec
	}
	return out
}

func validName(name string) error {
	if name == "" || safepath.ValidatePath(name) != nil {
		return ErrCorrupt
	}
	return nil
}

// parseMetadata decodes manifest + refs + chunk table and validates all
// structural invariants that do not depend on the encrypted/plain layout.
func parseMetadata(meta []byte, fileCount, chunkCount uint32) ([]Entry, []manifestRec, []uint32, []chunkMeta, error) {
	if uint64(fileCount) > uint64(len(meta))/35 || uint64(chunkCount) > uint64(len(meta))/ChunkEntrySize {
		return nil, nil, nil, nil, ErrCorrupt
	}
	entries := make([]Entry, 0, fileCount)
	recs := make([]manifestRec, 0, fileCount)
	seen := make(map[string]struct{}, fileCount)
	pos := 0
	var refsTotal uint64
	for i := uint32(0); i < fileCount; i++ {
		if len(meta)-pos < 2 {
			return nil, nil, nil, nil, ErrCorrupt
		}
		nlen := int(binary.LittleEndian.Uint16(meta[pos:]))
		pos += 2
		if nlen < 1 || len(meta)-pos < nlen+33 {
			return nil, nil, nil, nil, ErrCorrupt
		}
		name := string(meta[pos : pos+nlen])
		pos += nlen
		if validName(name) != nil {
			return nil, nil, nil, nil, ErrCorrupt
		}
		if _, ok := seen[name]; ok {
			return nil, nil, nil, nil, ErrCorrupt
		}
		seen[name] = struct{}{}
		var r manifestRec
		r.name = name
		typ := meta[pos]
		pos++
		if typ > 1 {
			return nil, nil, nil, nil, ErrCorrupt
		}
		r.isDir = typ == 1
		r.mode = os.FileMode(binary.LittleEndian.Uint32(meta[pos:]))
		if r.mode&^os.ModePerm != 0 {
			return nil, nil, nil, nil, ErrCorrupt
		}
		pos += 4
		r.mtimeSec = int64(binary.LittleEndian.Uint64(meta[pos:]))
		pos += 8
		r.mtimeNsec = binary.LittleEndian.Uint32(meta[pos:])
		if r.mtimeNsec >= 1_000_000_000 {
			return nil, nil, nil, nil, ErrCorrupt
		}
		pos += 4
		r.size = binary.LittleEndian.Uint64(meta[pos:])
		pos += 8
		r.firstChunk = binary.LittleEndian.Uint32(meta[pos:])
		pos += 4
		r.chunkCount = binary.LittleEndian.Uint32(meta[pos:])
		pos += 4
		if r.isDir {
			if r.size != 0 || r.chunkCount != 0 || r.firstChunk != 0 {
				return nil, nil, nil, nil, ErrCorrupt
			}
		} else {
			if uint64(r.firstChunk) != refsTotal || refsTotal+uint64(r.chunkCount) > maxRefs {
				return nil, nil, nil, nil, ErrCorrupt
			}
			refsTotal += uint64(r.chunkCount)
		}
		mode := r.mode
		if r.isDir {
			mode |= os.ModeDir
		}
		entries = append(entries, Entry{
			Name:     name,
			IsDir:    r.isDir,
			Size:     r.size,
			Modified: time.Unix(r.mtimeSec, int64(r.mtimeNsec)).UTC(),
			Mode:     mode,
		})
		recs = append(recs, r)
	}
	need := refsTotal*4 + uint64(chunkCount)*ChunkEntrySize
	if uint64(len(meta)-pos) != need {
		return nil, nil, nil, nil, ErrCorrupt
	}
	refs := make([]uint32, refsTotal)
	for i := range refs {
		refs[i] = binary.LittleEndian.Uint32(meta[pos:])
		pos += 4
		if refs[i] >= chunkCount {
			return nil, nil, nil, nil, ErrCorrupt
		}
	}
	chunks := make([]chunkMeta, chunkCount)
	var storedSum, rawSum uint64
	for i := range chunks {
		b := meta[pos : pos+ChunkEntrySize]
		pos += ChunkEntrySize
		c := &chunks[i]
		copy(c.hash[:], b[0:32])
		c.offset = binary.LittleEndian.Uint64(b[32:])
		c.storedLen = binary.LittleEndian.Uint32(b[40:])
		c.rawLen = binary.LittleEndian.Uint32(b[44:])
		c.codec = b[48]
		if c.offset != storedSum || c.rawLen == 0 || c.storedLen == 0 || c.codec > chunkZstd {
			return nil, nil, nil, nil, ErrCorrupt
		}
		if uint64(c.rawLen) > uint64(maxChunkMax) || uint64(c.storedLen) > uint64(c.rawLen)+uint64(c.rawLen)/8+1024+16 {
			return nil, nil, nil, nil, ErrCorrupt
		}
		storedSum += uint64(c.storedLen)
		if storedSum < uint64(c.storedLen) {
			return nil, nil, nil, nil, ErrCorrupt
		}
		rawSum += uint64(c.rawLen)
		if rawSum < uint64(c.rawLen) {
			return nil, nil, nil, nil, ErrCorrupt
		}
	}
	return entries, recs, refs, chunks, nil
}

func validateLayout(h header, entries []Entry, recs []manifestRec, refs []uint32, chunks []chunkMeta, size int64) error {
	if uint64(len(entries)) != uint64(h.fileCount) || uint64(len(chunks)) != uint64(h.chunkCount) {
		return ErrCorrupt
	}
	var storedSum, rawSum, entryRaw uint64
	for i := range chunks {
		c := &chunks[i]
		if uint64(c.rawLen) > uint64(h.chunkMax) {
			return ErrCorrupt
		}
		if h.flags&flagEncrypted != 0 && c.storedLen < 16 {
			return ErrCorrupt
		}
		storedSum += uint64(c.storedLen)
		rawSum += uint64(c.rawLen)
		if storedSum < uint64(c.storedLen) || rawSum < uint64(c.rawLen) {
			return ErrCorrupt
		}
	}
	for i := range entries {
		entryRaw += entries[i].Size
		if entryRaw < entries[i].Size {
			return ErrCorrupt
		}
	}
	if entryRaw != h.rawBytes || rawSum != h.uniqueBytes || storedSum != h.storedBytes {
		return ErrCorrupt
	}
	for i := range recs {
		r := &recs[i]
		if r.isDir {
			continue
		}
		if uint64(r.firstChunk)+uint64(r.chunkCount) > uint64(len(refs)) {
			return ErrCorrupt
		}
		var sz uint64
		for k := uint32(0); k < r.chunkCount; k++ {
			ci := refs[int(r.firstChunk)+int(k)]
			if int(ci) >= len(chunks) {
				return ErrCorrupt
			}
			sz += uint64(chunks[ci].rawLen)
			if sz < uint64(chunks[ci].rawLen) {
				return ErrCorrupt
			}
		}
		if sz != r.size {
			return ErrCorrupt
		}
	}
	// Every unique chunk must be referenced by at least one file entry.
	if len(chunks) > 0 {
		used := make([]bool, len(chunks))
		for _, ci := range refs {
			used[ci] = true
		}
		for _, u := range used {
			if !u {
				return ErrCorrupt
			}
		}
	}
	payloadStart := uint64(HeaderSize)
	if h.flags&flagEncrypted != 0 {
		payloadStart += CryptoHeaderSize
	}
	if payloadStart+storedSum != h.indexOffset {
		return ErrCorrupt
	}
	if h.indexOffset+TrailerSize > uint64(size) {
		return ErrCorrupt
	}
	return nil
}
