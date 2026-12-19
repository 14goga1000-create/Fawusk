package main

// ISO 9660 image reader (ISO 9660:1988 primary volume, Joliet supplementary
// volume and Rock Ridge names). Parsed in-process; no external tools.
import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf16"
)

const isoDefaultBlock = 2048
const isoMaxDirDepth = 128
const isoMaxDescriptors = 64

type isoExtent struct {
	lba    uint32
	length uint32
	block  uint32
	ext    uint8
}

type isoEntry struct {
	name      string
	dir       bool
	size      uint64
	date      time.Time
	dateKnown bool
	segments  []isoExtent
}

func (e *isoEntry) offset(seg isoExtent) int64 {
	return (int64(seg.lba) + int64(seg.ext)) * int64(seg.block)
}

func (e *isoEntry) reader(ra io.ReaderAt) io.Reader {
	if len(e.segments) == 1 {
		s := e.segments[0]
		return io.NewSectionReader(ra, e.offset(s), int64(s.length))
	}
	parts := make([]io.Reader, 0, len(e.segments))
	for _, s := range e.segments {
		parts = append(parts, io.NewSectionReader(ra, e.offset(s), int64(s.length)))
	}
	return io.MultiReader(parts...)
}

type isoDirRec struct {
	lba       uint32
	extAttr   uint8
	size      uint32
	flags     uint8
	date      time.Time
	dateKnown bool
	ident     []byte
	systemUse []byte
	multi     bool
	total     uint64      // exact (64-bit) sum of all segment lengths
	segs      [][3]uint32 // lba, length, extAttr for each (multi-)extent
}

func (r isoDirRec) isDir() bool { return r.flags&0x02 != 0 }

func (r *isoDirRec) addSegment(lba, length uint32, ext uint8) {
	if len(r.segs) == 0 {
		r.size = length
	} else {
		r.size += length
	}
	r.total += uint64(length)
	r.segs = append(r.segs, [3]uint32{lba, length, uint32(ext)})
}

type isoImage struct {
	ra          io.ReaderAt
	block       uint32
	rr          bool
	joliet      bool
	root        isoDirRec
	entries     []isoEntry
	dirBudget   int64
	entryBudget int
}

func isoDate(b []byte) (time.Time, bool) {
	if len(b) < 7 {
		return time.Time{}, false
	}
	y, mo, d, h, mi, s := int(b[0])+1900, int(b[1]), int(b[2]), int(b[3]), int(b[4]), int(b[5])
	if mo < 1 || mo > 12 || d < 1 || d > 31 || h > 23 || mi > 59 || s > 60 {
		return time.Time{}, false
	}
	t := time.Date(y, time.Month(mo), d, h, mi, s, 0, time.UTC)
	if t.Year() != y || int(t.Month()) != mo || t.Day() != d {
		return time.Time{}, false
	}
	off := int(int8(b[6]))
	if off >= -48 && off <= 52 {
		t = t.Add(-time.Duration(off) * 15 * time.Minute)
	}
	return t, true
}

// parseISODirRecord parses one directory record from b (which starts at the
// record length byte).
func parseISODirRecord(b []byte) (isoDirRec, error) {
	var r isoDirRec
	if len(b) < 34 || int(b[0]) < 34 || int(b[0]) > len(b) {
		return r, errors.New("bad directory record")
	}
	rec := b[:int(b[0])]
	r.extAttr = rec[1]
	r.lba = binary.LittleEndian.Uint32(rec[2:6])
	r.size = binary.LittleEndian.Uint32(rec[10:14])
	r.date, r.dateKnown = isoDate(rec[18:25])
	r.flags = rec[25]
	r.multi = r.flags&0x80 != 0
	n := int(rec[32])
	if 33+n > len(rec) {
		return r, errors.New("bad identifier length")
	}
	r.ident = append([]byte(nil), rec[33:33+n]...)
	su := 33 + n
	if su%2 == 1 {
		su++
	}
	if su < len(rec) {
		r.systemUse = append([]byte(nil), rec[su:]...)
	}
	return r, nil
}

func decodeISOIdent(ident []byte, joliet bool) string {
	if joliet {
		if len(ident)%2 != 0 {
			ident = ident[:len(ident)-1]
		}
		u := make([]uint16, 0, len(ident)/2)
		for i := 0; i+1 < len(ident); i += 2 {
			u = append(u, binary.BigEndian.Uint16(ident[i:i+2]))
		}
		s := string(utf16.Decode(u))
		return strings.TrimRight(stripISOVersion(s), ". ")
	}
	return strings.TrimRight(stripISOVersion(string(ident)), ". ")
}

func stripISOVersion(s string) string {
	if i := strings.LastIndex(s, ";"); i >= 0 {
		s = s[:i]
	}
	return s
}

// isoSystemUseName scans Rock Ridge SUSP entries for an alternate name (NM),
// symlink markers (SL/PX symlink) and continuation areas (CE).
func isoSystemUseName(su []byte, ra io.ReaderAt, block uint32, budget *int64) (name string, isLink bool, ok bool) {
	return isoSystemUseNameDepth(su, ra, block, budget, 0)
}

func isoSystemUseNameDepth(su []byte, ra io.ReaderAt, block uint32, budget *int64, depth int) (name string, isLink bool, ok bool) {
	if depth > 16 {
		return "", false, false
	}
	for len(su) >= 4 {
		l := int(su[2])
		if l < 4 || l > len(su) {
			break
		}
		ent := su[:l]
		data := ent[4:]
		switch string(ent[0:2]) {
		case "NM":
			if len(data) >= 1 {
				flags := data[0]
				if flags&0x02 != 0 || flags&0x04 != 0 {
					// current/parent placeholder, not a real alternate name
				} else {
					name += strings.TrimRight(string(data[1:]), "\x00")
					ok = true
				}
			}
		case "SL":
			isLink = true
		case "PX":
			if len(data) >= 4 {
				mode := binary.LittleEndian.Uint32(data[:4])
				if mode&0xF000 == 0xA000 {
					isLink = true
				}
			}
		case "CE":
			if len(data) >= 24 && ra != nil && budget != nil && *budget > 0 {
				lba := binary.LittleEndian.Uint32(data[0:4])
				off := binary.LittleEndian.Uint32(data[4:8])
				ln := binary.LittleEndian.Uint32(data[8:12])
				if ln > 0 && ln <= 1<<16 && int64(ln) <= *budget {
					*budget -= int64(ln)
					buf := make([]byte, ln)
					if _, e := ra.ReadAt(buf, int64(lba)*int64(block)+int64(off)); e == nil {
						n2, link2, ok2 := isoSystemUseNameDepth(buf, ra, block, budget, depth+1)
						if ok2 {
							name += n2
							ok = true
						}
						isLink = isLink || link2
					}
				}
			}
		}
		su = su[l:]
	}
	return name, isLink, ok
}

func isoHasRockRidge(su []byte) bool {
	for len(su) >= 4 {
		l := int(su[2])
		if l < 4 || l > len(su) {
			return false
		}
		if string(su[0:2]) == "SP" && l >= 7 && su[4] == 0xBE && su[5] == 0xEF {
			return true
		}
		su = su[l:]
	}
	return false
}

// isoDetectRR reads the root directory and looks for the SUSP "SP" record in
// the "." entry.
func isoDetectRR(ra io.ReaderAt, root isoDirRec, block uint32) bool {
	buf := make([]byte, block)
	if _, e := ra.ReadAt(buf, (int64(root.lba)+int64(root.extAttr))*int64(block)); e != nil {
		return false
	}
	for i := 0; i < len(buf); {
		l := int(buf[i])
		if l == 0 {
			break
		}
		if l < 34 || i+l > len(buf) {
			return false
		}
		r, e := parseISODirRecord(buf[i : i+l])
		if e != nil {
			return false
		}
		if len(r.ident) == 1 && r.ident[0] == 0 {
			return isoHasRockRidge(r.systemUse)
		}
		i += l
	}
	return false
}

// isoReadDir parses one directory extent into records (including "." and "..").
func isoReadDir(ra io.ReaderAt, dir isoDirRec, block uint32, budget *int64) ([]isoDirRec, error) {
	if dir.size == 0 || uint64(dir.size) > maxDirectory {
		return nil, errors.New("bad directory size")
	}
	if int64(dir.size) > *budget {
		return nil, errors.New("directory budget")
	}
	*budget -= int64(dir.size)
	var out []isoDirRec
	var pending *isoDirRec
	base := (int64(dir.lba) + int64(dir.extAttr)) * int64(block)
	buf := make([]byte, block)
	processed := uint32(0)
	for processed < dir.size {
		want := dir.size - processed
		if want > block {
			want = block
		}
		sector := buf[:want]
		if _, e := ra.ReadAt(sector, base+int64(processed)); e != nil {
			return nil, e
		}
		processed += want
		for i := 0; i < len(sector); {
			l := int(sector[i])
			if l == 0 {
				break
			}
			if l < 34 || i+l > len(sector) {
				return nil, errors.New("bad directory record")
			}
			r, e := parseISODirRecord(sector[i : i+l])
			if e != nil {
				return nil, e
			}
			i += l
			if len(r.ident) == 1 && (r.ident[0] == 0 || r.ident[0] == 1) {
				continue
			}
			if pending != nil {
				if string(r.ident) != string(pending.ident) {
					return nil, errors.New("broken multi-extent entry")
				}
				pending.addSegment(r.lba, r.size, r.extAttr)
				pending.multi = r.multi
				if !r.multi {
					out = append(out, *pending)
					pending = nil
					if len(out) > maxFiles {
						return nil, errors.New("too many directory entries")
					}
				}
				continue
			}
			if r.multi {
				r.addSegment(r.lba, r.size, r.extAttr)
				cp := r
				pending = &cp
				continue
			}
			r.addSegment(r.lba, r.size, r.extAttr)
			out = append(out, r)
			if len(out) > maxFiles {
				return nil, errors.New("too many directory entries")
			}
		}
	}
	if pending != nil {
		return nil, errors.New("unterminated multi-extent entry")
	}
	return out, nil
}

func parseISOVolume(ra io.ReaderAt, size int64) (*isoImage, error) {
	if size < 17*isoDefaultBlock {
		return nil, externalReadError(errors.New("image too small"))
	}
	img := &isoImage{ra: ra, block: isoDefaultBlock, dirBudget: int64(maxDirectory), entryBudget: maxFiles + 1}
	var pvd, joliet []byte
	buf := make([]byte, isoDefaultBlock)
	for s := 16; s < 16+isoMaxDescriptors; s++ {
		if int64(s+1)*isoDefaultBlock > size {
			break
		}
		if _, e := ra.ReadAt(buf, int64(s)*isoDefaultBlock); e != nil {
			break
		}
		if string(buf[1:6]) != "CD001" || buf[6] != 1 {
			continue
		}
		switch buf[0] {
		case 1:
			if pvd == nil {
				pvd = append([]byte(nil), buf...)
			}
		case 2:
			esc := string(buf[88:91])
			if (esc == "%/@" || esc == "%/C" || esc == "%/E") && joliet == nil {
				joliet = append([]byte(nil), buf...)
			}
		case 255:
			s = 1 << 30
		}
	}
	if pvd == nil {
		return nil, externalReadError(errors.New("ISO primary volume descriptor not found"))
	}
	bs := uint32(binary.LittleEndian.Uint16(pvd[128:130]))
	if bs < 512 || bs > 32768 || bs&(bs-1) != 0 {
		return nil, externalReadError(errors.New("unsupported ISO logical block size"))
	}
	img.block = bs
	root, e := parseISODirRecord(pvd[156:190])
	if e != nil {
		return nil, externalReadError(e)
	}
	img.root = root
	img.rr = isoDetectRR(ra, root, bs)
	if !img.rr && joliet != nil {
		jroot, je := parseISODirRecord(joliet[156:190])
		if je == nil {
			img.root = jroot
			img.joliet = true
		}
	}
	seen := map[uint32]bool{}
	if e := img.walkDir(img.root, "", 0, seen); e != nil {
		return nil, externalReadError(e)
	}
	return img, nil
}

func (v *isoImage) walkDir(dir isoDirRec, prefix string, depth int, seen map[uint32]bool) error {
	if depth > isoMaxDirDepth {
		return errors.New("ISO directory nesting is too deep")
	}
	key := dir.lba
	if seen[key] {
		return errors.New("ISO directory loop")
	}
	seen[key] = true
	defer delete(seen, key)
	recs, e := isoReadDir(v.ra, dir, v.block, &v.dirBudget)
	if e != nil {
		return e
	}
	for _, r := range recs {
		name := decodeISOIdent(r.ident, v.joliet)
		isLink := false
		if v.rr && len(r.systemUse) > 0 {
			budget := int64(1 << 20)
			if nm, link, ok := isoSystemUseName(r.systemUse, v.ra, v.block, &budget); ok || link {
				if ok {
					name = nm
				}
				isLink = isLink || link
			}
		}
		if isLink {
			return errors.New("ISO contains a symlink")
		}
		name = strings.TrimSpace(name)
		if name == "" || name == "." || name == ".." {
			continue
		}
		if strings.ContainsAny(name, "/\\\x00") {
			return errors.New("unsafe ISO entry name")
		}
		entry := isoEntry{name: prefix + name, dir: r.isDir(), date: r.date, dateKnown: r.dateKnown}
		if !entry.dir {
			for _, s := range r.segs {
				entry.segments = append(entry.segments, isoExtent{lba: s[0], length: s[1], block: v.block, ext: uint8(s[2])})
			}
			entry.size = r.total
		}
		v.entries = append(v.entries, entry)
		if len(v.entries) > v.entryBudget {
			return errors.New("too many ISO entries")
		}
		if entry.dir {
			if e := v.walkDir(r, entry.name+"/", depth+1, seen); e != nil {
				return e
			}
		}
	}
	return nil
}

type isoExternal struct {
	img    *isoImage
	closer io.Closer
	i      int
	cur    *isoEntry
}

func openISOExternal(p string) (externalReader, error) {
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	st, e := f.Stat()
	if e != nil {
		f.Close()
		return nil, e
	}
	img, e := parseISOVolume(f, st.Size())
	if e != nil {
		f.Close()
		return nil, e
	}
	return &isoExternal{img: img, closer: f}, nil
}

// openISOExternalAt parses an ISO 9660 image from random-access bytes or a
// private Temp file without requiring a filesystem path.
func openISOExternalAt(ra io.ReaderAt, size int64) (externalReader, error) {
	img, e := parseISOVolume(ra, size)
	if e != nil {
		return nil, e
	}
	return &isoExternal{img: img}, nil
}

func (x *isoExternal) Next() (archiveEntry, error) {
	if x.i >= len(x.img.entries) {
		return archiveEntry{}, io.EOF
	}
	e := &x.img.entries[x.i]
	x.i++
	x.cur = e
	mod := int64(0)
	if e.dateKnown {
		mod = e.date.Unix()
	}
	if e.dir {
		return archiveEntry{Name: e.name, Directory: true, Modified: mod, DateKnown: e.dateKnown}, nil
	}
	return archiveEntry{Name: e.name, Size: e.size, SizeKnown: true, Modified: mod, DateKnown: e.dateKnown}, nil
}

func (x *isoExternal) Open() (io.ReadCloser, error) {
	if x.cur == nil || x.cur.dir {
		return io.NopCloser(strings.NewReader("")), nil
	}
	return io.NopCloser(x.cur.reader(x.img.ra)), nil
}
func (x *isoExternal) Random() bool { return true }
func (x *isoExternal) Close() error {
	if x.closer != nil {
		return x.closer.Close()
	}
	return nil
}
