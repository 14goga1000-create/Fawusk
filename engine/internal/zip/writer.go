package zip

import (
	"engine/v2/internal/errfmt"
	"io"
	"strings"
	"time"

	"engine/v2/internal/checksum"
	"engine/v2/internal/deflate"
	"engine/v2/internal/encode"
)

// Entry describes a complete in-memory entry for Writer.AddEntry.
type Entry struct {
	// Name is the entry name; backslashes are stored as forward slashes and
	// a trailing slash marks a directory.
	Name string
	// Modified is stored in the MS-DOS date/time fields (2 second
	// resolution); the zero time is stored as zero fields.
	Modified time.Time
	// Method is Store (0) or Deflate (8). The zero value is Store.
	Method uint16
	// Data is the entry's uncompressed content.
	Data []byte
}

// WriterOptions configures a Writer. The zero value produces standard
// archives with automatic Zip64 records when a limit is reached.
type WriterOptions struct {
	// Level selects the DEFLATE effort: 0/2 default, 1 fastest, 3..9 best.
	Level int
	// ForceZip64 writes Zip64 extra fields for every entry and a Zip64 end
	// of central directory record even when all values fit in 32 bits. It is
	// useful for exercising Zip64 readers and for pipelines that require
	// Zip64 structures unconditionally.
	ForceZip64 bool
}

// Writer creates a ZIP archive by streaming it to an io.Writer. Entries are
// written one at a time in order: create an entry with Create (or Add /
// AddEntry), write its data, and close it before starting the next. Close
// writes the central directory and end records. Entry data is written with
// zeroed local header sizes and a trailing data descriptor (general purpose
// flag bit 3); the central directory carries the authoritative sizes and
// CRC-32.
type Writer struct {
	w         io.Writer
	opts      WriterOptions
	offset    uint64
	dir       []dirEntry
	open      int
	usedZip64 bool
	closed    bool
	err       error
}

// dirEntry is the metadata collected for an entry's central directory record.
type dirEntry struct {
	name       []byte
	flags      uint16
	method     uint16
	modTime    uint16
	modDate    uint16
	crc        uint32
	compSize   uint64
	uncompSize uint64
	offset     uint64
	zip64      bool
	extAttrs   uint32
}

// NewWriter returns a Writer that appends a ZIP archive to w using default
// options.
func NewWriter(w io.Writer) *Writer {
	return NewWriterOptions(w, WriterOptions{})
}

// NewWriterOptions is like NewWriter with explicit options.
func NewWriterOptions(w io.Writer, opts WriterOptions) *Writer {
	return &Writer{w: w, opts: opts}
}

func (w *Writer) write(p []byte) error {
	if w.err != nil {
		return w.err
	}
	if len(p) == 0 {
		return nil
	}
	n, err := w.w.Write(p)
	if n != len(p) && err == nil {
		err = io.ErrShortWrite
	}
	if err != nil {
		w.err = err
		return err
	}
	w.offset += uint64(len(p))
	return nil
}

// FileWriter writes the data of one entry created by Writer.Create.
type FileWriter struct {
	w            *Writer
	method       uint16
	name         []byte
	offset       uint64
	flags        uint16
	modTime      uint16
	modDate      uint16
	crc          uint32
	uncompressed uint64
	compressed   uint64
	dw           *deflate.Writer
	closed       bool
	extAttrs     uint32
}

// compCounter forwards compressed bytes from the deflate encoder to the
// archive writer and counts them.
type compCounter struct {
	fw *FileWriter
}

func (c compCounter) Write(p []byte) (int, error) {
	if err := c.fw.w.write(p); err != nil {
		return 0, err
	}
	c.fw.compressed += uint64(len(p))
	return len(p), nil
}

// Create starts a new entry and returns a FileWriter for its uncompressed
// data. method must be Store or Deflate; modified is stored with MS-DOS
// date/time resolution. Names are UTF-8, limited to 65535 bytes, must not
// contain NUL, and have backslashes converted to forward slashes.
//
// The entry must be closed before creating another entry or closing the
// Writer. Calling Create while another entry is still open returns
// ErrEntryOpen.
func (w *Writer) Create(name string, method uint16, modified time.Time) (*FileWriter, error) {
	return w.createAttrs(name, method, modified, 0)
}

// CreateAttrs is like Create with explicit central-directory external
// attributes (for example Unix mode << 16). Zero keeps the default DOS
// directory attribute behavior.
func (w *Writer) CreateAttrs(name string, method uint16, modified time.Time, extAttrs uint32) (*FileWriter, error) {
	return w.createAttrs(name, method, modified, extAttrs)
}

func (w *Writer) createAttrs(name string, method uint16, modified time.Time, extAttrs uint32) (*FileWriter, error) {
	if w.closed {
		return nil, ErrClosed
	}
	if w.err != nil {
		return nil, w.err
	}
	if w.open > 0 {
		return nil, errfmt.Errorf("%w: close the previous entry first", ErrEntryOpen)
	}
	if method != Store && method != Deflate {
		return nil, errfmt.Errorf("%w: %d", ErrUnsupported, method)
	}
	norm := strings.ReplaceAll(name, `\`, `/`)
	if norm == "" || strings.IndexByte(norm, 0) >= 0 || len(norm) > 0xffff {
		return nil, errfmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	nameBytes := []byte(norm)
	modDate, modTime := timeToDosTime(modified)
	version := uint16(20)
	if w.opts.ForceZip64 {
		version = 45
	}
	flags := uint16(flagsDataDescriptor | flagsUTF8)
	var hdr [localHeaderLen]byte
	encode.PutUint32LE(hdr[0:], sigLocalHeader)
	encode.PutUint16LE(hdr[4:], version)
	encode.PutUint16LE(hdr[6:], flags)
	encode.PutUint16LE(hdr[8:], method)
	encode.PutUint16LE(hdr[10:], modTime)
	encode.PutUint16LE(hdr[12:], modDate)
	// CRC-32 and sizes are zero in the local header; the data descriptor
	// after the data and the central directory carry the real values.
	encode.PutUint16LE(hdr[26:], uint16(len(nameBytes)))
	encode.PutUint16LE(hdr[28:], 0)
	entryOff := w.offset
	if err := w.write(hdr[:]); err != nil {
		return nil, err
	}
	if err := w.write(nameBytes); err != nil {
		return nil, err
	}
	fw := &FileWriter{
		w:        w,
		method:   method,
		name:     nameBytes,
		offset:   entryOff,
		flags:    flags,
		modTime:  modTime,
		modDate:  modDate,
		extAttrs: extAttrs,
	}
	if method == Deflate {
		lvl := deflate.Default
		switch {
		case w.opts.Level == 1:
			lvl = deflate.Fastest
		case w.opts.Level >= 3 && w.opts.Level <= 9:
			lvl = deflate.Level(w.opts.Level)
		}
		dw, err := deflate.NewWriter(compCounter{fw: fw}, lvl)
		if err != nil {
			w.err = err
			return nil, err
		}
		fw.dw = dw
	}
	w.open++
	return fw, nil
}

// Write compresses (for Deflate) or buffers (for Store) p into the entry,
// updating the running CRC-32 and sizes. Writing after Close returns
// ErrClosed.
func (f *FileWriter) Write(p []byte) (int, error) {
	if f.closed {
		return 0, ErrClosed
	}
	if len(p) == 0 {
		return 0, nil
	}
	if f.w.err != nil {
		return 0, f.w.err
	}
	f.crc = checksum.CRC32IEEEUpdate(f.crc, p)
	f.uncompressed += uint64(len(p))
	if f.method == Deflate {
		return f.dw.Write(p)
	}
	if err := f.w.write(p); err != nil {
		return 0, err
	}
	f.compressed += uint64(len(p))
	return len(p), nil
}

// Close finishes the entry: it flushes the deflate stream if needed, writes
// the data descriptor and records the entry for the central directory. It
// does not close the Writer. Close is idempotent.
func (f *FileWriter) Close() error {
	if f.closed {
		return f.w.err
	}
	f.closed = true
	f.w.open--
	if f.w.err != nil {
		return f.w.err
	}
	if f.method == Deflate {
		if err := f.dw.Close(); err != nil {
			return err
		}
	} else {
		f.compressed = f.uncompressed
	}
	zip64 := f.w.opts.ForceZip64 || f.compressed >= 0xffffffff || f.uncompressed >= 0xffffffff || f.offset >= 0xffffffff
	var desc [24]byte
	encode.PutUint32LE(desc[0:], sigDataDescriptor)
	encode.PutUint32LE(desc[4:], f.crc)
	n := 16
	if zip64 {
		encode.PutUint64LE(desc[8:], f.compressed)
		encode.PutUint64LE(desc[16:], f.uncompressed)
		n = 24
	} else {
		encode.PutUint32LE(desc[8:], uint32(f.compressed))
		encode.PutUint32LE(desc[12:], uint32(f.uncompressed))
	}
	if err := f.w.write(desc[:n]); err != nil {
		return err
	}
	f.w.dir = append(f.w.dir, dirEntry{
		name:       f.name,
		flags:      f.flags,
		method:     f.method,
		modTime:    f.modTime,
		modDate:    f.modDate,
		crc:        f.crc,
		compSize:   f.compressed,
		uncompSize: f.uncompressed,
		offset:     f.offset,
		zip64:      zip64,
		extAttrs:   f.extAttrs,
	})
	if zip64 {
		f.w.usedZip64 = true
	}
	return nil
}

// Add writes a complete entry in one call. See Create for name and method
// rules. If the entry's data cannot be written, the writer becomes unusable
// and the error is returned.
func (w *Writer) Add(name string, data []byte, method uint16, modified time.Time) error {
	fw, err := w.Create(name, method, modified)
	if err != nil {
		return err
	}
	if len(data) > 0 {
		if _, err := fw.Write(data); err != nil {
			fw.Close() // release the open-entry slot; the writer error is sticky
			return err
		}
	}
	return fw.Close()
}

// AddEntry writes a complete Entry in one call.
func (w *Writer) AddEntry(e Entry) error {
	return w.Add(e.Name, e.Data, e.Method, e.Modified)
}

// Close writes the central directory, Zip64 end records if needed, and the
// end of central directory record. It does not close the underlying writer.
// Calling Close while an entry is still open returns ErrEntryOpen and leaves
// the Writer open so the entry can be closed first.
func (w *Writer) Close() error {
	if w.closed {
		return w.err
	}
	if w.err != nil {
		return w.err
	}
	if w.open > 0 {
		return errfmt.Errorf("%w: %d open entries", ErrEntryOpen, w.open)
	}
	w.closed = true
	cdStart := w.offset
	for i := range w.dir {
		if err := w.writeCentralRecord(&w.dir[i]); err != nil {
			return err
		}
	}
	cdSize := w.offset - cdStart
	count := uint64(len(w.dir))
	needZip64 := w.opts.ForceZip64 || w.usedZip64 || count >= 0xffff || cdSize >= 0xffffffff || cdStart >= 0xffffffff
	if needZip64 {
		var rec [zip64EOCDLen + zip64LocatorLen]byte
		// Zip64 end of central directory record.
		encode.PutUint32LE(rec[0:], sigZip64EOCD)
		encode.PutUint64LE(rec[4:], zip64MinRecord)
		encode.PutUint16LE(rec[12:], 45) // version made by
		encode.PutUint16LE(rec[14:], 45) // version needed
		encode.PutUint32LE(rec[16:], 0)  // number of this disk
		encode.PutUint32LE(rec[20:], 0)  // disk with start of central directory
		encode.PutUint64LE(rec[24:], count)
		encode.PutUint64LE(rec[32:], count)
		encode.PutUint64LE(rec[40:], cdSize)
		encode.PutUint64LE(rec[48:], cdStart)
		// Zip64 end of central directory locator.
		encode.PutUint32LE(rec[56:], sigZip64Locator)
		encode.PutUint32LE(rec[60:], 0)        // disk with the Zip64 EOCD record
		encode.PutUint64LE(rec[64:], w.offset) // offset of the Zip64 EOCD record
		encode.PutUint32LE(rec[72:], 1)        // total number of disks
		if err := w.write(rec[:]); err != nil {
			return err
		}
	}
	var eocd [eocdLen]byte
	encode.PutUint32LE(eocd[0:], sigEOCD)
	if needZip64 {
		// Saturate the classic fields so every reader consults the Zip64
		// end record.
		encode.PutUint16LE(eocd[8:], 0xffff)
		encode.PutUint16LE(eocd[10:], 0xffff)
		encode.PutUint32LE(eocd[12:], 0xffffffff)
		encode.PutUint32LE(eocd[16:], 0xffffffff)
	} else {
		encode.PutUint16LE(eocd[8:], uint16(count))
		encode.PutUint16LE(eocd[10:], uint16(count))
		encode.PutUint32LE(eocd[12:], uint32(cdSize))
		encode.PutUint32LE(eocd[16:], uint32(cdStart))
	}
	if err := w.write(eocd[:]); err != nil {
		return err
	}
	return nil
}

// writeCentralRecord writes one central directory header, its Zip64 extra
// field if needed, and the stored entry name.
func (w *Writer) writeCentralRecord(e *dirEntry) error {
	version := uint16(20)
	var extra [4 + 24]byte
	extraLen := 0
	compField := e.compSize
	uncompField := e.uncompSize
	offField := e.offset
	if e.zip64 {
		version = 45
		compField, uncompField, offField = 0xffffffff, 0xffffffff, 0xffffffff
		encode.PutUint16LE(extra[0:], zip64ExtraID)
		encode.PutUint16LE(extra[2:], 24)
		// Zip64 extra field order: uncompressed, compressed, local header offset.
		encode.PutUint64LE(extra[4:], e.uncompSize)
		encode.PutUint64LE(extra[12:], e.compSize)
		encode.PutUint64LE(extra[20:], e.offset)
		extraLen = len(extra)
	}
	var hdr [centralHeaderLen]byte
	encode.PutUint32LE(hdr[0:], sigCentralHeader)
	madeBy := version // version made by (MS-DOS compatible)
	if e.extAttrs>>16 != 0 {
		madeBy = 0x0300 | version // Unix host + external Unix mode
	}
	encode.PutUint16LE(hdr[4:], madeBy)
	encode.PutUint16LE(hdr[6:], version) // version needed to extract
	encode.PutUint16LE(hdr[8:], e.flags)
	encode.PutUint16LE(hdr[10:], e.method)
	encode.PutUint16LE(hdr[12:], e.modTime)
	encode.PutUint16LE(hdr[14:], e.modDate)
	encode.PutUint32LE(hdr[16:], e.crc)
	encode.PutUint32LE(hdr[20:], uint32(compField))
	encode.PutUint32LE(hdr[24:], uint32(uncompField))
	encode.PutUint16LE(hdr[28:], uint16(len(e.name)))
	encode.PutUint16LE(hdr[30:], uint16(extraLen))
	encode.PutUint16LE(hdr[32:], 0) // file comment length
	encode.PutUint16LE(hdr[34:], 0) // disk number start
	encode.PutUint16LE(hdr[36:], 0) // internal file attributes
	extAttrs := e.extAttrs
	if extAttrs == 0 && len(e.name) > 0 && e.name[len(e.name)-1] == '/' {
		extAttrs = 0x10 // MS-DOS directory attribute
	}
	encode.PutUint32LE(hdr[38:], extAttrs)
	encode.PutUint32LE(hdr[42:], uint32(offField))
	if err := w.write(hdr[:]); err != nil {
		return err
	}
	if err := w.write(e.name); err != nil {
		return err
	}
	if extraLen > 0 {
		if err := w.write(extra[:extraLen]); err != nil {
			return err
		}
	}
	return nil
}
