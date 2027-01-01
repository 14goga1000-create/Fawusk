package sevenzip

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"math/bits"
	"time"
	"unicode/utf16"
)

// Header element IDs from the 7z format specification.
const (
	idEnd                   = 0x00
	idHeader                = 0x01
	idArchiveProperties     = 0x02
	idAdditionalStreamsInfo = 0x03
	idMainStreamsInfo       = 0x04
	idFilesInfo             = 0x05
	idPackInfo              = 0x06
	idUnpackInfo            = 0x07
	idSubStreamsInfo        = 0x08
	idSize                  = 0x09
	idCRC                   = 0x0A
	idFolder                = 0x0B
	idCodersUnpackSize      = 0x0C
	idNumUnpackStream       = 0x0D
	idEmptyStream           = 0x0E
	idEmptyFile             = 0x0F
	idAnti                  = 0x10
	idName                  = 0x11
	idCTime                 = 0x12
	idATime                 = 0x13
	idMTime                 = 0x14
	idWinAttributes         = 0x15
	idComment               = 0x16
	idEncodedHeader         = 0x17
	idStartPos              = 0x18
	idDummy                 = 0x19
)

// Safety limits. 7z headers and folder descriptions are tiny in practice;
// these caps make sure corrupt or hostile input cannot trigger huge
// allocations or unbounded loops.
const (
	maxHeaderSize      = 64 << 20
	maxFiles           = 1 << 20
	maxFolders         = 1 << 20
	maxCodersPerFolder = 64
	maxFolderStreams   = 256
	maxPackStreams     = 1 << 22
	maxSubStreams      = 1 << 21
	maxPropsSize       = 1 << 24
	maxNameBytes       = 1 << 20
	maxFolderSize      = 1 << 30
	maxPackedSize      = 1 << 31
	maxHeaderDepth     = 3
)

var (
	errTruncated = fmt.Errorf("%w: unexpected end of data", ErrCorrupt)
)

// cursor is a small bounds-checked reader over an in-memory header buffer.
type cursor struct {
	b   []byte
	pos int
}

func (c *cursor) rem() int { return len(c.b) - c.pos }

func (c *cursor) readByte() (byte, error) {
	if c.pos >= len(c.b) {
		return 0, errTruncated
	}
	v := c.b[c.pos]
	c.pos++
	return v, nil
}

func (c *cursor) readBytes(n int) ([]byte, error) {
	if n < 0 || n > c.rem() {
		return nil, errTruncated
	}
	v := c.b[c.pos : c.pos+n]
	c.pos += n
	return v, nil
}

func (c *cursor) readUint32() (uint32, error) {
	b, err := c.readBytes(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

func (c *cursor) readUint64LE() (uint64, error) {
	b, err := c.readBytes(8)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint64(b), nil
}

// readNumber decodes the variable length 7z number encoding.
func (c *cursor) readNumber() (uint64, error) {
	b, err := c.readByte()
	if err != nil {
		return 0, err
	}
	extra := bits.LeadingZeros8(^b)
	if extra == 8 {
		return c.readUint64LE()
	}
	var v uint64
	if extra > 0 {
		rest, err := c.readBytes(extra)
		if err != nil {
			return 0, err
		}
		for i := 0; i < extra; i++ {
			v |= uint64(rest[i]) << (8 * uint(i))
		}
	}
	mask := byte(0xFF >> uint(extra))
	v |= uint64(b&mask) << (8 * uint(extra))
	return v, nil
}

// readNumberBound decodes a number and rejects values above max.
func (c *cursor) readNumberBound(max uint64) (uint64, error) {
	v, err := c.readNumber()
	if err != nil {
		return 0, err
	}
	if v > max {
		return 0, fmt.Errorf("%w: value %d exceeds limit %d", ErrCorrupt, v, max)
	}
	return v, nil
}

func readBoolVector(c *cursor, n uint64) ([]bool, error) {
	if n > maxFiles {
		return nil, fmt.Errorf("%w: too many flags", ErrCorrupt)
	}
	out := make([]bool, 0, n)
	var cur byte
	var mask byte
	for i := uint64(0); i < n; i++ {
		if mask == 0 {
			b, err := c.readByte()
			if err != nil {
				return nil, err
			}
			cur = b
			mask = 0x80
		}
		out = append(out, cur&mask != 0)
		mask >>= 1
	}
	return out, nil
}

func readAllDefined(c *cursor, n uint64) ([]bool, error) {
	b, err := c.readByte()
	if err != nil {
		return nil, err
	}
	if b != 0 {
		out := make([]bool, n)
		for i := range out {
			out[i] = true
		}
		return out, nil
	}
	return readBoolVector(c, n)
}

func readDigests(c *cursor, n uint64) ([]uint32, []bool, error) {
	if n > maxFiles {
		return nil, nil, fmt.Errorf("%w: too many digests", ErrCorrupt)
	}
	defined, err := readAllDefined(c, n)
	if err != nil {
		return nil, nil, err
	}
	crcs := make([]uint32, n)
	for i := uint64(0); i < n; i++ {
		if defined[i] {
			v, err := c.readUint32()
			if err != nil {
				return nil, nil, err
			}
			crcs[i] = v
		}
	}
	return crcs, defined, nil
}

type coder struct {
	id        []byte
	numIn     uint64
	numOut    uint64
	props     []byte
	inStart   uint64
	outStart  uint64
	encrypted bool
}

type bindPair struct {
	in  uint64
	out uint64
}

type folder struct {
	coders        []coder
	bindPairs     []bindPair
	totalIn       uint64
	totalOut      uint64
	packedStreams uint64
	packedIn      []uint64 // folder input index for each packed stream, in pack order
	unpackSizes   []uint64
	finalOut      uint64
	unpackSize    uint64
	crc           uint32
	crcDefined    bool
	encrypted     bool

	packStart  int // index of this folder's first packed stream
	packOffset uint64

	firstSub      int
	numSub        int
	subSizes      []uint64
	subCRCs       []uint32
	subCRCDefined []bool
}

func (f *folder) boundOut(in uint64) (uint64, bool) {
	for _, bp := range f.bindPairs {
		if bp.in == in {
			return bp.out, true
		}
	}
	return 0, false
}

func (f *folder) finalOutputSize() uint64 {
	if f.finalOut < uint64(len(f.unpackSizes)) {
		return f.unpackSizes[f.finalOut]
	}
	return 0
}

type packInfo struct {
	pos        uint64
	sizes      []uint64
	crcs       []uint32
	crcDefined []bool
}

type substream struct {
	folder     int
	offset     uint64
	size       uint64
	crc        uint32
	crcDefined bool
}

type streamsInfo struct {
	pack    *packInfo
	folders []*folder
	subs    []substream
}

type rawFile struct {
	name         string
	hasStream    bool
	isEmptyFile  bool
	anti         bool
	attrs        uint32
	attrsDefined bool
	mtime        time.Time
}

type headerData struct {
	streams *streamsInfo
	files   []*rawFile
}

type parseContext struct {
	ra       io.ReaderAt
	size     int64
	password string
}

func parsePackInfo(c *cursor) (*packInfo, error) {
	p := &packInfo{}
	var err error
	if p.pos, err = c.readNumber(); err != nil {
		return nil, err
	}
	n, err := c.readNumberBound(maxPackStreams)
	if err != nil {
		return nil, err
	}
	sizesRead := false
	for {
		id, err := c.readByte()
		if err != nil {
			return nil, err
		}
		switch id {
		case idSize:
			if sizesRead {
				return nil, fmt.Errorf("%w: duplicate pack sizes", ErrCorrupt)
			}
			sizesRead = true
			p.sizes = make([]uint64, n)
			for i := range p.sizes {
				v, err := c.readNumber()
				if err != nil {
					return nil, err
				}
				if v > maxPackedSize {
					return nil, fmt.Errorf("%w: packed stream too large", ErrCorrupt)
				}
				p.sizes[i] = v
			}
		case idCRC:
			p.crcs, p.crcDefined, err = readDigests(c, n)
			if err != nil {
				return nil, err
			}
		case idEnd:
			if n > 0 && !sizesRead {
				return nil, fmt.Errorf("%w: missing packed stream sizes", ErrCorrupt)
			}
			return p, nil
		default:
			return nil, fmt.Errorf("%w: unexpected pack info id 0x%02x", ErrCorrupt, id)
		}
	}
}

func parseCoder(c *cursor) (coder, error) {
	var cd coder
	flags, err := c.readByte()
	if err != nil {
		return cd, err
	}
	if flags&0xC0 != 0 {
		return cd, fmt.Errorf("%w: reserved coder flag bits set", ErrCorrupt)
	}
	idSize := int(flags & 0x0F)
	if idSize < 1 || idSize > 15 {
		return cd, fmt.Errorf("%w: invalid coder id size %d", ErrCorrupt, idSize)
	}
	id, err := c.readBytes(idSize)
	if err != nil {
		return cd, err
	}
	cd.id = append([]byte(nil), id...)
	cd.numIn, cd.numOut = 1, 1
	if flags&0x10 != 0 {
		if cd.numIn, err = c.readNumberBound(maxFolderStreams); err != nil {
			return cd, err
		}
		if cd.numOut, err = c.readNumberBound(maxFolderStreams); err != nil {
			return cd, err
		}
	}
	if cd.numIn == 0 || cd.numOut == 0 {
		return cd, fmt.Errorf("%w: coder with zero streams", ErrCorrupt)
	}
	if flags&0x20 != 0 {
		n, err := c.readNumberBound(maxPropsSize)
		if err != nil {
			return cd, err
		}
		props, err := c.readBytes(int(n))
		if err != nil {
			return cd, err
		}
		cd.props = append([]byte(nil), props...)
	}
	if isAESID(cd.id) {
		// Encryption is reported as a ReadError; keep parsing so the rest of
		// the archive structure is validated consistently.
		cd.encrypted = true
	}
	return cd, nil
}

func parseFolder(c *cursor) (*folder, error) {
	f := &folder{}
	nCoders, err := c.readNumberBound(maxCodersPerFolder)
	if err != nil {
		return nil, err
	}
	if nCoders == 0 {
		return nil, fmt.Errorf("%w: folder without coders", ErrCorrupt)
	}
	f.coders = make([]coder, nCoders)
	for i := range f.coders {
		cd, err := parseCoder(c)
		if err != nil {
			return nil, err
		}
		cd.inStart = f.totalIn
		cd.outStart = f.totalOut
		if f.totalIn+cd.numIn > maxFolderStreams || f.totalOut+cd.numOut > maxFolderStreams {
			return nil, fmt.Errorf("%w: too many streams in folder", ErrCorrupt)
		}
		f.totalIn += cd.numIn
		f.totalOut += cd.numOut
		f.coders[i] = cd
	}
	if f.totalIn < f.totalOut || f.totalOut == 0 {
		return nil, fmt.Errorf("%w: invalid folder stream counts", ErrCorrupt)
	}
	nBind := f.totalOut - 1
	if nBind > maxFolderStreams {
		return nil, fmt.Errorf("%w: too many bind pairs", ErrCorrupt)
	}
	f.bindPairs = make([]bindPair, nBind)
	inUsed := make([]bool, f.totalIn)
	outUsed := make([]bool, f.totalOut)
	for i := range f.bindPairs {
		in, err := c.readNumberBound(maxFolderStreams)
		if err != nil {
			return nil, err
		}
		out, err := c.readNumberBound(maxFolderStreams)
		if err != nil {
			return nil, err
		}
		if in >= f.totalIn || out >= f.totalOut || inUsed[in] || outUsed[out] {
			return nil, fmt.Errorf("%w: invalid bind pair", ErrCorrupt)
		}
		inUsed[in] = true
		outUsed[out] = true
		f.bindPairs[i] = bindPair{in: in, out: out}
	}
	if f.totalIn < nBind {
		return nil, fmt.Errorf("%w: invalid folder stream counts", ErrCorrupt)
	}
	f.packedStreams = f.totalIn - nBind
	if f.packedStreams == 0 {
		return nil, fmt.Errorf("%w: folder without packed streams", ErrCorrupt)
	}
	f.packedIn = make([]uint64, 0, f.packedStreams)
	if f.packedStreams == 1 {
		for i := uint64(0); i < f.totalIn; i++ {
			if !inUsed[i] {
				f.packedIn = append(f.packedIn, i)
				break
			}
		}
		if len(f.packedIn) != 1 {
			return nil, fmt.Errorf("%w: cannot locate packed input", ErrCorrupt)
		}
	} else {
		seen := make([]bool, f.totalIn)
		for i := uint64(0); i < f.packedStreams; i++ {
			in, err := c.readNumberBound(maxFolderStreams)
			if err != nil {
				return nil, err
			}
			if in >= f.totalIn || inUsed[in] || seen[in] {
				return nil, fmt.Errorf("%w: invalid packed stream index", ErrCorrupt)
			}
			seen[in] = true
			f.packedIn = append(f.packedIn, in)
		}
	}
	// Exactly one folder output stream is not consumed by a bind pair.
	found := false
	for i := uint64(0); i < f.totalOut; i++ {
		if !outUsed[i] {
			if found {
				return nil, fmt.Errorf("%w: multiple unbound outputs", ErrCorrupt)
			}
			f.finalOut = i
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("%w: no folder output stream", ErrCorrupt)
	}
	for _, cd := range f.coders {
		if cd.encrypted {
			f.encrypted = true
			break
		}
	}
	return f, nil
}

func parseUnpackInfo(c *cursor) ([]*folder, error) {
	id, err := c.readByte()
	if err != nil {
		return nil, err
	}
	if id != idFolder {
		return nil, fmt.Errorf("%w: expected folder list, got 0x%02x", ErrCorrupt, id)
	}
	nFolders, err := c.readNumberBound(maxFolders)
	if err != nil {
		return nil, err
	}
	if nFolders == 0 {
		return nil, fmt.Errorf("%w: no folders in unpack info", ErrCorrupt)
	}
	external, err := c.readByte()
	if err != nil {
		return nil, err
	}
	if external != 0 {
		return nil, fmt.Errorf("%w: external folder data", ErrUnsupported)
	}
	folders := make([]*folder, nFolders)
	for i := range folders {
		f, err := parseFolder(c)
		if err != nil {
			return nil, err
		}
		folders[i] = f
	}
	id, err = c.readByte()
	if err != nil {
		return nil, err
	}
	if id != idCodersUnpackSize {
		return nil, fmt.Errorf("%w: expected coder unpack sizes, got 0x%02x", ErrCorrupt, id)
	}
	for _, f := range folders {
		f.unpackSizes = make([]uint64, f.totalOut)
		for i := range f.unpackSizes {
			v, err := c.readNumber()
			if err != nil {
				return nil, err
			}
			if v > maxFolderSize {
				return nil, fmt.Errorf("%w: folder unpack size too large", ErrCorrupt)
			}
			f.unpackSizes[i] = v
		}
		f.unpackSize = f.finalOutputSize()
	}
	for {
		id, err := c.readByte()
		if err != nil {
			return nil, err
		}
		switch id {
		case idCRC:
			crcs, defined, err := readDigests(c, nFolders)
			if err != nil {
				return nil, err
			}
			for i, f := range folders {
				f.crc = crcs[i]
				f.crcDefined = defined[i]
			}
		case idEnd:
			return folders, nil
		default:
			return nil, fmt.Errorf("%w: unexpected unpack info id 0x%02x", ErrCorrupt, id)
		}
	}
}

type subStreamMeta struct {
	num     uint64
	sizes   []uint64
	crcs    []uint32
	defined []bool
	crcSet  bool
}

func parseSubStreamsInfo(c *cursor, si *streamsInfo) error {
	n := len(si.folders)
	meta := make([]subStreamMeta, n)
	total := uint64(0)
	for i := range meta {
		meta[i].num = 1
		total++
	}
	numStreamsSeen := false
	sizeSeen := false
	for {
		id, err := c.readByte()
		if err != nil {
			return err
		}
		switch id {
		case idNumUnpackStream:
			if numStreamsSeen || sizeSeen {
				return fmt.Errorf("%w: misordered substream info", ErrCorrupt)
			}
			numStreamsSeen = true
			total = 0
			for i := range meta {
				v, err := c.readNumberBound(maxSubStreams)
				if err != nil {
					return err
				}
				meta[i].num = v
				total += v
				if total > maxSubStreams {
					return fmt.Errorf("%w: too many substreams", ErrCorrupt)
				}
			}
		case idSize:
			if sizeSeen {
				return fmt.Errorf("%w: duplicate substream sizes", ErrCorrupt)
			}
			sizeSeen = true
			for i, f := range si.folders {
				m := &meta[i]
				if m.num == 0 {
					continue
				}
				m.sizes = make([]uint64, m.num)
				var sum uint64
				for j := uint64(0); j+1 < m.num; j++ {
					v, err := c.readNumber()
					if err != nil {
						return err
					}
					if v > f.unpackSize-sum {
						return fmt.Errorf("%w: substream sizes exceed folder size", ErrCorrupt)
					}
					m.sizes[j] = v
					sum += v
				}
				m.sizes[m.num-1] = f.unpackSize - sum
			}
		case idCRC:
			// Digests are stored for every substream except those of folders
			// that have exactly one substream and already carry a folder CRC
			// in UnpackInfo.
			digests := uint64(0)
			for i := range meta {
				if meta[i].num != 1 || !si.folders[i].crcDefined {
					digests += meta[i].num
				}
				if digests > maxSubStreams {
					return fmt.Errorf("%w: too many substream digests", ErrCorrupt)
				}
			}
			crcs, defined, err := readDigests(c, digests)
			if err != nil {
				return err
			}
			pos := uint64(0)
			for i := range meta {
				if meta[i].num == 1 && si.folders[i].crcDefined {
					continue
				}
				m := &meta[i]
				m.crcs = append([]uint32(nil), crcs[pos:pos+m.num]...)
				m.defined = append([]bool(nil), defined[pos:pos+m.num]...)
				m.crcSet = true
				pos += m.num
			}
		case idEnd:
			goto done
		default:
			return fmt.Errorf("%w: unexpected substream info id 0x%02x", ErrCorrupt, id)
		}
	}
done:
	if sizeSeen && !numStreamsSeen {
		// Sizes may only be present when the counts are explicit; with the
		// default of one stream per folder no sizes are stored on disk.
		return fmt.Errorf("%w: substream sizes without counts", ErrCorrupt)
	}
	for i, f := range si.folders {
		m := &meta[i]
		if m.num == 0 {
			f.numSub = 0
			continue
		}
		if m.sizes == nil {
			if m.num != 1 {
				return fmt.Errorf("%w: missing substream sizes", ErrCorrupt)
			}
			m.sizes = []uint64{f.unpackSize}
		}
		if !m.crcSet {
			if m.num == 1 {
				m.crcs = []uint32{f.crc}
				m.defined = []bool{f.crcDefined}
			} else {
				m.crcs = make([]uint32, m.num)
				m.defined = make([]bool, m.num)
			}
		}
		if len(m.sizes) != int(m.num) || len(m.crcs) != int(m.num) || len(m.defined) != int(m.num) {
			return fmt.Errorf("%w: substream metadata mismatch", ErrCorrupt)
		}
		f.numSub = int(m.num)
		// Temporarily stash per-folder substream data; parseStreamsInfo turns
		// it into the flat substream list.
		f.subSizes = m.sizes
		f.subCRCs = m.crcs
		f.subCRCDefined = m.defined
	}
	return nil
}

func parseStreamsInfo(c *cursor) (*streamsInfo, error) {
	si := &streamsInfo{}
	unpackSeen := false
	for {
		id, err := c.readByte()
		if err != nil {
			return nil, err
		}
		switch id {
		case idPackInfo:
			if si.pack != nil {
				return nil, fmt.Errorf("%w: duplicate pack info", ErrCorrupt)
			}
			if si.pack, err = parsePackInfo(c); err != nil {
				return nil, err
			}
		case idUnpackInfo:
			if unpackSeen {
				return nil, fmt.Errorf("%w: duplicate unpack info", ErrCorrupt)
			}
			unpackSeen = true
			if si.folders, err = parseUnpackInfo(c); err != nil {
				return nil, err
			}
		case idSubStreamsInfo:
			if !unpackSeen {
				return nil, fmt.Errorf("%w: substream info before unpack info", ErrCorrupt)
			}
			if err := parseSubStreamsInfo(c, si); err != nil {
				return nil, err
			}
		case idEnd:
			goto done
		default:
			return nil, fmt.Errorf("%w: unexpected streams info id 0x%02x", ErrCorrupt, id)
		}
	}
done:
	if len(si.folders) == 0 {
		if si.pack != nil && len(si.pack.sizes) > 0 {
			return nil, fmt.Errorf("%w: packed streams without folders", ErrCorrupt)
		}
		return si, nil
	}
	if si.pack == nil {
		return nil, fmt.Errorf("%w: folders without pack info", ErrCorrupt)
	}
	packIdx := 0
	for _, f := range si.folders {
		if f.packedStreams > uint64(len(si.pack.sizes)-packIdx) {
			return nil, fmt.Errorf("%w: not enough packed stream sizes", ErrCorrupt)
		}
		f.packStart = packIdx
		packIdx += int(f.packedStreams)
	}
	if packIdx != len(si.pack.sizes) {
		return nil, fmt.Errorf("%w: packed stream count mismatch", ErrCorrupt)
	}
	subCount := 0
	for i, f := range si.folders {
		if f.subSizes == nil {
			// No substream section was present: one substream per folder.
			f.subSizes = []uint64{f.unpackSize}
			f.subCRCs = []uint32{f.crc}
			f.subCRCDefined = []bool{f.crcDefined}
			f.numSub = 1
		}
		f.firstSub = len(si.subs)
		subCount += f.numSub
		if subCount > maxSubStreams {
			return nil, fmt.Errorf("%w: too many substreams", ErrCorrupt)
		}
		var off uint64
		for j := 0; j < f.numSub; j++ {
			sz := f.subSizes[j]
			if sz > f.unpackSize-off {
				return nil, fmt.Errorf("%w: substream exceeds folder size", ErrCorrupt)
			}
			si.subs = append(si.subs, substream{
				folder:     i,
				offset:     off,
				size:       sz,
				crc:        f.subCRCs[j],
				crcDefined: f.subCRCDefined[j],
			})
			off += sz
		}
		// Release temporary per-folder substream metadata.
		f.subSizes, f.subCRCs, f.subCRCDefined = nil, nil, nil
	}
	return si, nil
}

func parseFilesInfo(c *cursor) ([]*rawFile, error) {
	nFiles, err := c.readNumberBound(maxFiles)
	if err != nil {
		return nil, err
	}
	files := make([]*rawFile, nFiles)
	for i := range files {
		files[i] = &rawFile{hasStream: true}
	}
	var emptyStream []bool
	var emptyFile []bool
	var anti []bool
	var names []string
	emptyCount := 0
	for {
		id, err := c.readByte()
		if err != nil {
			return nil, err
		}
		if id == idEnd {
			break
		}
		sz, err := c.readNumberBound(maxHeaderSize)
		if err != nil {
			return nil, err
		}
		if sz > uint64(c.rem()) {
			return nil, errTruncated
		}
		data, _ := c.readBytes(int(sz))
		pc := &cursor{b: data}
		switch id {
		case idEmptyStream:
			emptyStream, err = readBoolVector(pc, nFiles)
			if err != nil {
				return nil, err
			}
			// Trailing padding bits in the property are allowed.
			emptyCount = 0
			for _, v := range emptyStream {
				if v {
					emptyCount++
				}
			}
		case idEmptyFile:
			if emptyStream == nil {
				return nil, fmt.Errorf("%w: empty file flags before empty stream flags", ErrCorrupt)
			}
			if emptyFile, err = readBoolVector(pc, uint64(emptyCount)); err != nil {
				return nil, err
			}
		case idAnti:
			if emptyStream == nil {
				return nil, fmt.Errorf("%w: anti flags before empty stream flags", ErrCorrupt)
			}
			if anti, err = readBoolVector(pc, uint64(emptyCount)); err != nil {
				return nil, err
			}
		case idName:
			if names, err = parseNames(pc, nFiles); err != nil {
				return nil, err
			}
		case idMTime, idCTime, idATime:
			times, _, err := parseTimes(pc, nFiles)
			if err != nil {
				return nil, err
			}
			if id == idMTime {
				for i, t := range times {
					files[i].mtime = t
				}
			}
		case idWinAttributes:
			all, err := pc.readByte()
			if err != nil {
				return nil, err
			}
			var defined []bool
			if all != 0 {
				defined = make([]bool, nFiles)
				for i := range defined {
					defined[i] = true
				}
			} else {
				if defined, err = readBoolVector(pc, nFiles); err != nil {
					return nil, err
				}
			}
			if err := skipExternalRef(pc); err != nil {
				return nil, err
			}
			for i := range files {
				if !defined[i] {
					continue
				}
				v, err := pc.readUint32()
				if err != nil {
					return nil, err
				}
				files[i].attrs = v
				files[i].attrsDefined = true
			}
		default:
			// Unknown / informational properties (comment, start pos, dummy)
			// are skipped using their declared size.
		}
	}
	if names == nil {
		if nFiles > 0 {
			return nil, fmt.Errorf("%w: files without names", ErrCorrupt)
		}
		names = []string{}
	}
	if uint64(len(names)) != nFiles {
		return nil, fmt.Errorf("%w: wrong number of file names", ErrCorrupt)
	}
	ei := 0
	for i, f := range files {
		f.name = names[i]
		if emptyStream != nil && emptyStream[i] {
			f.hasStream = false
			isEmptyFile := emptyFile != nil && emptyFile[ei]
			isAnti := anti != nil && anti[ei]
			f.anti = isAnti
			f.isEmptyFile = isEmptyFile && !isAnti
			ei++
		} else {
			f.hasStream = true
		}
	}
	if emptyFile != nil && emptyCount != ei {
		return nil, fmt.Errorf("%w: empty file flags mismatch", ErrCorrupt)
	}
	return files, nil
}

func parseNames(pc *cursor, nFiles uint64) ([]string, error) {
	external, err := pc.readByte()
	if err != nil {
		return nil, err
	}
	if external != 0 {
		return nil, fmt.Errorf("%w: external file names", ErrUnsupported)
	}
	raw := pc.b[pc.pos:]
	names := make([]string, 0, nFiles)
	start := 0
	for i := uint64(0); i < nFiles; i++ {
		end := -1
		for j := start; j+2 <= len(raw); j += 2 {
			if raw[j] == 0 && raw[j+1] == 0 {
				end = j
				break
			}
		}
		if end < 0 {
			return nil, fmt.Errorf("%w: unterminated file name", ErrCorrupt)
		}
		if end-start > maxNameBytes {
			return nil, fmt.Errorf("%w: file name too long", ErrCorrupt)
		}
		units := make([]uint16, 0, (end-start)/2)
		for j := start; j < end; j += 2 {
			units = append(units, binary.LittleEndian.Uint16(raw[j:]))
		}
		names = append(names, string(utf16.Decode(units)))
		start = end + 2
	}
	return names, nil
}

// skipExternalRef reads the External flag that follows the defined-bit
// vector in time and attribute properties. External data streams are not
// supported.
func skipExternalRef(pc *cursor) error {
	external, err := pc.readByte()
	if err != nil {
		return err
	}
	if external != 0 {
		return fmt.Errorf("%w: external property data", ErrUnsupported)
	}
	return nil
}

func parseTimes(pc *cursor, nFiles uint64) ([]time.Time, []bool, error) {
	defined, err := readAllDefined(pc, nFiles)
	if err != nil {
		return nil, nil, err
	}
	if err := skipExternalRef(pc); err != nil {
		return nil, nil, err
	}
	out := make([]time.Time, nFiles)
	for i := uint64(0); i < nFiles; i++ {
		if !defined[i] {
			continue
		}
		ft, err := pc.readUint64LE()
		if err != nil {
			return nil, nil, err
		}
		out[i] = filetimeToTime(ft)
	}
	return out, defined, nil
}

// Windows FILETIME epoch (1601-01-01) offset in 100ns units to Unix epoch.
const filetimeUnixEpoch = 116444736000000000

// maxFiletime is roughly year 9999 in FILETIME units.
const maxFiletime = 2650467743999999999

func filetimeToTime(ft uint64) time.Time {
	if ft == 0 || ft > maxFiletime {
		return time.Time{}
	}
	if ft < filetimeUnixEpoch {
		return time.Time{}
	}
	d := ft - filetimeUnixEpoch
	return time.Unix(int64(d/10000000), int64(d%10000000)*100).UTC()
}

func skipArchiveProperties(c *cursor) error {
	for {
		id, err := c.readByte()
		if err != nil {
			return err
		}
		if id == idEnd {
			return nil
		}
		sz, err := c.readNumberBound(maxHeaderSize)
		if err != nil {
			return err
		}
		if sz > uint64(c.rem()) {
			return errTruncated
		}
		if _, err := c.readBytes(int(sz)); err != nil {
			return err
		}
	}
}

func parseHeader(ctx *parseContext, data []byte, depth int) (*headerData, error) {
	if depth > maxHeaderDepth {
		return nil, fmt.Errorf("%w: nested encoded headers too deep", ErrCorrupt)
	}
	c := &cursor{b: data}
	id, err := c.readByte()
	if err != nil {
		return nil, err
	}
	if id == idEncodedHeader {
		si, err := parseStreamsInfo(c)
		if err != nil {
			return nil, err
		}
		if len(si.folders) != 1 {
			return nil, fmt.Errorf("%w: encoded header must have one folder", ErrCorrupt)
		}
		f := si.folders[0]
		if f.unpackSize > maxHeaderSize {
			return nil, fmt.Errorf("%w: encoded header too large", ErrCorrupt)
		}
		if f.encrypted && ctx.password == "" {
			return nil, &ReadError{Encrypted: true, Err: ErrEncrypted}
		}
		decoded, err := decodeFolderWithPassword(ctx.ra, ctx.size, si, 0, maxHeaderSize, ctx.password)
		if err != nil {
			return nil, err
		}
		if uint64(len(decoded)) != f.unpackSize {
			return nil, fmt.Errorf("%w: encoded header size mismatch", ErrCorrupt)
		}
		return parseHeader(ctx, decoded, depth+1)
	}
	if id != idHeader {
		return nil, fmt.Errorf("%w: unexpected header id 0x%02x", ErrCorrupt, id)
	}
	hd := &headerData{}
	for {
		id, err := c.readByte()
		if err != nil {
			return nil, err
		}
		switch id {
		case idEnd:
			if hd.streams == nil {
				hd.streams = &streamsInfo{}
			}
			return hd, nil
		case idArchiveProperties:
			if err := skipArchiveProperties(c); err != nil {
				return nil, err
			}
		case idAdditionalStreamsInfo:
			// Additional streams back external file properties. They are
			// parsed for structural validation but otherwise ignored.
			if _, err := parseStreamsInfo(c); err != nil {
				return nil, err
			}
		case idMainStreamsInfo:
			if hd.streams != nil {
				return nil, fmt.Errorf("%w: duplicate main streams info", ErrCorrupt)
			}
			si, err := parseStreamsInfo(c)
			if err != nil {
				return nil, err
			}
			hd.streams = si
		case idFilesInfo:
			if hd.files != nil {
				return nil, fmt.Errorf("%w: duplicate files info", ErrCorrupt)
			}
			files, err := parseFilesInfo(c)
			if err != nil {
				return nil, err
			}
			hd.files = files
		default:
			return nil, fmt.Errorf("%w: unexpected header element 0x%02x", ErrCorrupt, id)
		}
	}
}

// checkStartHeaderCRC validates the CRC over the start header (bytes 12..31).
func checkStartHeaderCRC(hdr []byte) error {
	if len(hdr) < 32 {
		return errTruncated
	}
	want := binary.LittleEndian.Uint32(hdr[8:12])
	if got := crc32.ChecksumIEEE(hdr[12:32]); got != want {
		return fmt.Errorf("%w: start header CRC mismatch", ErrCorrupt)
	}
	return nil
}

func validSignature(hdr []byte) bool {
	if len(hdr) < 32 {
		return false
	}
	sig := [6]byte{'7', 'z', 0xBC, 0xAF, 0x27, 0x1C}
	for i := range sig {
		if hdr[i] != sig[i] {
			return false
		}
	}
	// Major version 0 covers every 7z archive ever published.
	return hdr[6] == 0
}

// errIfTooBig is a small helper for overflow-safe bounds checks.
func rangeFits(offset, length, size uint64) bool {
	if offset > size || length > size-offset {
		return false
	}
	return offset+length >= offset
}
