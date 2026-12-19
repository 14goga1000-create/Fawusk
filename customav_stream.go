package main

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// Streaming content analysis for files larger than the 16 MiB deep-analysis
// sample. Byte rules see every byte with bounded memory: one reused buffer
// holds the overlap tail plus at most one 1 MiB chunk, while avWriter keeps at
// most 16 MiB of sample for identity/deep parsing.
const avChunkSize = 1 << 20
const avStreamOverlap = 256 << 10
const avURLFindingLimit = 64
const avEmbeddedPEOffsetLimit = 4 << 20
const avLongLineChunk = 64 << 10
const avPEPendingLimit = 1 << 16

// avPEPending is an embedded-PE candidate whose declared PE header lies past
// the end of the window where its MZ was seen. It is resolved when a later
// window reaches hdrAbs; this covers e_lfanew offsets larger than the overlap.
type avPEPending struct {
	mz, hdr uint64
}

var avPDFTerms = []string{"/javascript", "/js", "/openaction", "/aa ", "/launch", "/embeddedfile", "/submitform"}
var avELFterms = []string{"curl ", "wget ", "bash -c", "/dev/tcp/", "ld_preload", "ptrace", "crontab", "xmrig", "monero"}

type avStream struct {
	run  *avRun
	name string
	kind string
	ext  string

	isScript bool
	context  bool // contextual line analysis for text files and scripts
	srcCode  bool // source-code extension: mask comments/literals
	srcHash  bool // source-code extension with '#' line comments

	overlap int
	pos     uint64 // bytes already processed through scanWindow
	done    bool

	// buf holds the overlap tail (tailLen bytes) followed by pending new
	// bytes for the next chunk. Capacity is bounded by overlap+avChunkSize.
	// low is a reusable ASCII-lowercase copy of the current window.
	buf     []byte
	tailLen int
	low     []byte

	// Real byte immediately before the current window start (when known) for
	// multiline ^/$ line-boundary decisions, plus a reusable padded window
	// (one non-newline NUL context byte at a synthetic left/right window edge)
	// for LineAware regex signatures.
	winPrev      byte
	winPrevKnown bool
	linePad      []byte

	// v2 streaming matcher states (persistent across windows; each new byte is
	// visited once instead of re-scanning the overlap tail).
	containsState int32
	highState     int32
	pdfState      int32
	elfState      int32
	b64Run        int
	fullFile      bool // whole file scanned in one final window; analyze handles signatures directly

	sigHits      []bool
	highHit      []bool // raw high-risk strings for PE/PDF binaries only
	pdfActiveHit []bool
	elfHit       []bool

	// Contextual evidence for text files and scripts (see customav_intel.go).
	codeState   avCodeState
	mask        []byte // reusable masked copy of the current source-code line
	evStrong    bool
	evHits      []string
	evSeen      map[string]bool
	scrDownload bool
	scrURL      bool
	scrB64      bool

	// Unique structurally suspicious URL hosts (bounded by avURLFindingLimit).
	urlHosts    []string
	urlHostSeen map[string]bool

	// Embedded-PE candidates crossing a window boundary.
	pePending    []avPEPending
	pePendingSet map[uint64]bool
}

func newAVStream(run *avRun, name, kind, ext string) *avStream {
	s := &avStream{run: run, name: name, kind: kind, ext: ext, overlap: avStreamOverlap, sigHits: make([]bool, len(run.signatures))}
	for i := range run.signatures {
		sig := &run.signatures[i]
		if sig.Type == "contains" && len(sig.Pattern)-1 > s.overlap {
			s.overlap = len(sig.Pattern) - 1
		}
	}
	s.isScript = avScripts[ext]
	s.context = s.isScript || kind == "text"
	if avCodeExts[ext] && !s.isScript {
		s.srcCode = true
		s.srcHash = avHashCodeExts[ext]
	}
	switch kind {
	case "pe", "pdf":
		s.highHit = make([]bool, len(avHighBytes))
	}
	if kind == "pdf" {
		s.pdfActiveHit = make([]bool, len(avPDFTerms))
	}
	if kind == "elf" {
		s.elfHit = make([]bool, len(avELFterms))
	}
	return s
}

func (w *avWriter) streamWrite(p []byte) {
	if w.stream == nil {
		if len(w.sample) < 512 {
			w.pending = append(w.pending, p...)
			return
		}
		w.stream = newAVStream(w.run, w.name, avMagic(w.sample), strings.ToLower(path.Ext(w.name)))
		if len(w.pending) > 0 {
			w.stream.feed(w.pending)
			w.pending = nil
		}
	}
	w.stream.feed(p)
}

func (s *avStream) appendBuf(p []byte) {
	if len(p) == 0 {
		return
	}
	need := len(s.buf) + len(p)
	if need > cap(s.buf) {
		newCap := cap(s.buf) * 2
		if newCap < need {
			newCap = need
		}
		maxCap := s.overlap + avChunkSize
		if newCap > maxCap {
			newCap = maxCap
		}
		if newCap < need {
			newCap = need
		}
		nb := make([]byte, len(s.buf), newCap)
		copy(nb, s.buf)
		s.buf = nb
	}
	s.buf = append(s.buf, p...)
}

func (s *avStream) feed(p []byte) {
	for len(p) > 0 {
		pending := len(s.buf) - s.tailLen
		space := avChunkSize - pending
		take := len(p)
		if take > space {
			take = space
		}
		s.appendBuf(p[:take])
		p = p[take:]
		if len(s.buf)-s.tailLen == avChunkSize {
			s.processBuffer(false)
		}
	}
}

func (s *avStream) processBuffer(final bool) {
	newBytes := len(s.buf) - s.tailLen
	if newBytes <= 0 {
		return
	}
	window := s.buf
	windowStart := s.pos - uint64(s.tailLen)
	newStart := s.pos
	s.pos += uint64(newBytes)
	s.scanWindow(window, windowStart, newStart, s.pos, final)
	keep := s.overlap
	if keep > len(window) {
		keep = len(window)
	}
	// Remember the real byte immediately before the next window start. It is
	// window[len(window)-keep-1] when the next window starts later than this
	// one; if keep == len(window) the next window starts at the same offset
	// and the previous byte stays unchanged. Read it before copy() overwrites
	// the overlapping region.
	nextPrevIdx := len(window) - keep - 1
	if nextPrevIdx >= 0 {
		s.winPrev = window[nextPrevIdx]
		s.winPrevKnown = true
	} else if nextPrevIdx < -1 {
		s.winPrevKnown = false
	}
	if keep > 0 {
		copy(s.buf, window[len(window)-keep:])
	}
	s.buf = s.buf[:keep]
	s.tailLen = keep
}

// padLineWindow returns a reusable copy of window with a synthetic non-newline
// (NUL) byte prepended when the window starts mid-line and/or appended when
// it does not end at EOF. With that padding, regexp's multiline ^/$ cannot
// treat a synthetic chunk edge as a real line boundary; real '\n' bytes inside
// the window keep their normal meaning. prefix is 0 or 1 and realLen is the
// exclusive end of the real window bytes in the returned buffer.
func (s *avStream) padLineWindow(window []byte, final, leftSafe bool) (buf []byte, prefix, realLen int) {
	if !leftSafe {
		prefix = 1
	}
	suffix := 0
	if !final {
		suffix = 1
	}
	total := prefix + len(window) + suffix
	if cap(s.linePad) < total {
		s.linePad = make([]byte, total)
	} else {
		s.linePad = s.linePad[:total]
	}
	buf = s.linePad
	if prefix == 1 {
		buf[0] = 0
	}
	copy(buf[prefix:], window)
	if suffix == 1 {
		buf[prefix+len(window)] = 0
	}
	return buf, prefix, prefix + len(window)
}

// matchLinePadded reports whether re has a match wholly inside the real
// window bytes [prefix, realLen) of padded. Matches touching the synthetic
// context NULs are ignored (a right-edge match is re-evaluated in the next
// overlapping window or at EOF, where real context is available).
func matchLinePadded(re *regexp.Regexp, padded []byte, prefix, realLen int) bool {
	// At most one leading sentinel match and one trailing sentinel match can
	// be invalid; a small bound keeps memory constant even for broad patterns.
	matches := re.FindAllIndex(padded, 4)
	for _, m := range matches {
		if m[0] >= prefix && m[1] <= realLen {
			return true
		}
	}
	return false
}

func (s *avStream) markTermHits(low []byte, terms []string, flags []bool) {
	for i, term := range terms {
		if !flags[i] && bytes.Contains(low, []byte(term)) {
			flags[i] = true
		}
	}
}

// fillLow returns an ASCII-lowercase copy of src in the reusable low buffer.
// All lowercase terms are ASCII; ASCII folding is identical to bytes.ToLower
// for them and avoids allocating every chunk.
func (s *avStream) fillLow(src []byte) []byte {
	return s.fillLowFrom(src, 0)
}

func (s *avStream) fillLowFrom(src []byte, start int) []byte {
	if cap(s.low) < len(src) {
		s.low = make([]byte, len(src))
	} else {
		s.low = s.low[:len(src)]
	}
	low := s.low
	if start < 0 {
		start = 0
	}
	if start > len(src) {
		start = len(src)
	}
	for i := start; i < len(src); i++ {
		c := src[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		low[i] = c
	}
	return low
}

func (s *avStream) scanWindow(window []byte, windowStart, newStart, windowEnd uint64, final bool) {
	leftSafe := windowStart == 0 || (s.winPrevKnown && s.winPrev == '\n')
	lineNeedPad := !(leftSafe && final)
	linePadReady := false
	var lineBuf []byte
	var linePrefix, lineRealLen int
	newOff := 0
	if newStart > windowStart {
		d := newStart - windowStart
		if d > uint64(len(window)) {
			d = uint64(len(window))
		}
		newOff = int(d)
	}
	newBytes := window[newOff:]
	if !s.fullFile {
		if ac := s.run.containsAC; ac != nil {
			ac.feedSigHits(&s.containsState, newBytes, s.sigHits)
		}
		for _, idx := range s.run.slowContains {
			if !s.sigHits[idx] && bytes.Contains(window, s.run.signatures[idx].Pattern) {
				s.sigHits[idx] = true
			}
		}
		for _, idx := range s.run.regexSigs {
			if s.sigHits[idx] {
				continue
			}
			sig := &s.run.signatures[idx]
			// Multiline ^/$ (OpBeginLine/OpEndLine) must respect real line
			// boundaries: pad synthetic window edges with non-newline context
			// so regexp cannot treat a chunk edge as a line start/end. Text
			// anchors (^/\A, $/\z without multiline mode) are valid only at
			// the true file start/EOF.
			if sig.LineAware {
				if (sig.AnchorStart && windowStart != 0) || (sig.AnchorEnd && !final) {
					continue
				}
				if !lineNeedPad {
					if sig.Regex.Match(window) {
						s.sigHits[idx] = true
					}
				} else {
					if !linePadReady {
						lineBuf, linePrefix, lineRealLen = s.padLineWindow(window, final, leftSafe)
						linePadReady = true
					}
					if matchLinePadded(sig.Regex, lineBuf, linePrefix, lineRealLen) {
						s.sigHits[idx] = true
					}
				}
				continue
			}
			if sig.AnchorStart || sig.AnchorEnd {
				switch {
				case sig.AnchorStart && sig.AnchorEnd:
					if final && windowStart == 0 && sig.Regex.Match(window) {
						s.sigHits[idx] = true
					}
				case sig.AnchorStart:
					if windowStart == 0 && sig.Regex.Match(window) {
						s.sigHits[idx] = true
					}
				case sig.AnchorEnd:
					if final && sig.Regex.Match(window) {
						s.sigHits[idx] = true
					}
				}
				continue
			}
			if sig.Regex.Match(window) {
				s.sigHits[idx] = true
			}
		}
	}
	var low []byte
	if s.context {
		ctxStart := 0
		if newOff > 0 {
			if j := bytes.LastIndexByte(window[:newOff], '\n'); j >= 0 {
				ctxStart = j + 1
			}
		}
		low = s.fillLowFrom(window, ctxStart)
	}
	if s.context && low != nil {
		s.scanContext(window, low, windowStart, newStart, windowEnd, final)
	}
	if s.isScript && !s.scrB64 {
		run := s.b64Run
		for _, c := range newBytes {
			if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/' {
				run++
				if run >= 160 {
					s.scrB64 = true
					break
				}
			} else {
				run = 0
			}
		}
		s.b64Run = run
	}
	if s.highHit != nil {
		avHighAC.feedFlags(&s.highState, newBytes, s.highHit)
	}
	if s.pdfActiveHit != nil {
		avPDFAC.feedFlags(&s.pdfState, newBytes, s.pdfActiveHit)
	}
	if s.elfHit != nil {
		avELFAC.feedFlags(&s.elfState, newBytes, s.elfHit)
	}
	if s.kind == "pdf" {
		s.scanURLs(window, windowStart, windowEnd, final)
	}
	if s.kind != "pe" && s.kind != "zip" && s.kind != "text" {
		s.scanEmbeddedPE(window, windowStart)
	}
}

// scanAll runs the streaming analysis once over a complete file that fits the
// 16 MiB sample. Signatures are evaluated directly in analyze() for full
// files, so this path skips the signature window loop and sees every byte as
// one final window (no overlap re-scans).
func (s *avStream) scanAll(b []byte) {
	if s == nil || s.done {
		return
	}
	s.fullFile = true
	s.scanWindow(b, 0, 0, uint64(len(b)), true)
	s.pos = uint64(len(b))
	s.done = true
}

func (s *avStream) scanURLs(window []byte, windowStart, windowEnd uint64, final bool) {
	s.collectURLs(window, windowStart, final)
}

func (s *avStream) addEmbeddedPE(mz uint64) {
	s.run.add("medium", "EMBEDDED_PE_SIGNATURE", s.name, fmt.Sprintf(tr("Смещение %d"), mz), "review", 25)
}

func (s *avStream) scanEmbeddedPE(window []byte, windowStart uint64) {
	windowEnd := windowStart + uint64(len(window))
	// Resolve candidates whose PE header arrived in this window. A candidate
	// is created when MZ is seen more than the remaining window bytes before
	// its declared header (e_lfanew up to 4 MiB), so with a 256 KiB overlap
	// the next window could no longer see the MZ.
	if len(s.pePending) > 0 {
		kept := s.pePending[:0]
		for _, c := range s.pePending {
			if c.hdr+4 <= windowEnd {
				if c.hdr >= windowStart {
					at := c.hdr - windowStart
					if bytes.Equal(window[at:at+4], []byte("PE\x00\x00")) {
						s.addEmbeddedPE(c.mz)
					}
				}
				delete(s.pePendingSet, c.mz)
				continue
			}
			kept = append(kept, c)
		}
		for i := len(kept); i < len(s.pePending); i++ {
			s.pePending[i] = avPEPending{}
		}
		s.pePending = kept
	}
	search := 0
	for search+1 < len(window) {
		idx := bytes.Index(window[search:], []byte("MZ"))
		if idx < 0 {
			return
		}
		pos := search + idx
		search = pos + 1
		if pos+64 > len(window) {
			continue
		}
		off := int(uint32(window[pos+60]) | uint32(window[pos+61])<<8 | uint32(window[pos+62])<<16 | uint32(window[pos+63])<<24)
		if off <= 0 || off >= avEmbeddedPEOffsetLimit {
			continue
		}
		absMZ := windowStart + uint64(pos)
		hdrAbs := absMZ + uint64(off)
		if hdrAbs+4 <= windowEnd {
			if bytes.Equal(window[pos+off:pos+off+4], []byte("PE\x00\x00")) {
				s.addEmbeddedPE(absMZ)
			}
			continue
		}
		if s.pePendingSet[absMZ] || len(s.pePending) >= avPEPendingLimit {
			continue
		}
		if s.pePendingSet == nil {
			s.pePendingSet = map[uint64]bool{}
		}
		s.pePendingSet[absMZ] = true
		s.pePending = append(s.pePending, avPEPending{mz: absMZ, hdr: hdrAbs})
	}
}

func (s *avStream) finish() {
	if s == nil || s.done {
		return
	}
	if len(s.buf) > s.tailLen {
		// The final partial chunk knows that it ends at EOF.
		s.processBuffer(true)
	} else if s.tailLen > 0 {
		// The last full chunk was processed as non-final. Re-check its
		// retained tail so a URL or text line ending exactly at EOF is not
		// dropped, including an incomplete line in the final tail.
		tail := s.buf[:s.tailLen]
		tailStart := s.pos - uint64(s.tailLen)
		tailLeftSafe := tailStart == 0 || (s.winPrevKnown && s.winPrev == '\n')
		for i := range s.run.signatures {
			if s.sigHits[i] {
				continue
			}
			sig := &s.run.signatures[i]
			if sig.Type != "regex" {
				continue
			}
			if sig.LineAware {
				// The last full chunk was processed as non-final, so multiline
				// ^/$ matches ending at its synthetic right edge were deferred.
				// Re-check the retained tail with EOF as the real right boundary
				// (left context is the real winPrev). Matches needing the true
				// file start were already handled in the first window.
				if sig.AnchorStart && tailStart != 0 {
					continue
				}
				if tailLeftSafe {
					if sig.Regex.Match(tail) {
						s.sigHits[i] = true
					}
				} else {
					if cap(s.linePad) < len(tail)+1 {
						s.linePad = make([]byte, len(tail)+1)
					} else {
						s.linePad = s.linePad[:len(tail)+1]
					}
					s.linePad[0] = 0
					copy(s.linePad[1:], tail)
					if matchLinePadded(sig.Regex, s.linePad, 1, 1+len(tail)) {
						s.sigHits[i] = true
					}
				}
				continue
			}
			if sig.AnchorEnd && !sig.AnchorStart && sig.Regex.Match(tail) {
				s.sigHits[i] = true
			}
		}
		if s.context {
			s.finishTailContext()
		}
		if s.kind == "pdf" {
			s.scanURLs(tail, s.pos-uint64(s.tailLen), s.pos, true)
		}
	}
	s.done = true
}

func (s *avStream) release() {
	if s == nil {
		return
	}
	s.buf = nil
	s.low = nil
	s.mask = nil
	s.linePad = nil
	s.pePending = nil
	s.pePendingSet = nil
	s.urlHostSeen = nil
}

func (s *avStream) hitList(terms []string, flags []bool) []string {
	var hits []string
	for i, term := range terms {
		if i < len(flags) && flags[i] {
			hits = append(hits, term)
		}
	}
	return hits
}
