package main

import (
	"bytes"
	"fmt"
	"path"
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

	urlHosts  []string
	urlStarts map[uint64]bool
	urlCount  int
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
	if keep > 0 {
		copy(s.buf, window[len(window)-keep:])
	}
	s.buf = s.buf[:keep]
	s.tailLen = keep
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
	if cap(s.low) < len(src) {
		s.low = make([]byte, len(src))
	} else {
		s.low = s.low[:len(src)]
	}
	low := s.low
	for i, c := range src {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		low[i] = c
	}
	return low
}

func (s *avStream) scanWindow(window []byte, windowStart, newStart, windowEnd uint64, final bool) {
	for i := range s.run.signatures {
		if s.sigHits[i] {
			continue
		}
		sig := &s.run.signatures[i]
		switch sig.Type {
		case "contains":
			if bytes.Contains(window, sig.Pattern) {
				s.sigHits[i] = true
			}
		case "regex":
			if sig.Regex.Match(window) {
				s.sigHits[i] = true
			}
		}
	}
	needLower := s.context || s.highHit != nil || s.pdfActiveHit != nil || s.elfHit != nil
	var low []byte
	if needLower {
		low = s.fillLow(window)
	}
	if s.context && low != nil {
		s.scanContext(window, low, windowStart, newStart, windowEnd, final)
	}
	if s.isScript && !s.scrB64 && avLongB64.Match(window) {
		s.scrB64 = true
	}
	if s.highHit != nil {
		s.markTermHits(low, avHighBytes, s.highHit)
	}
	if s.pdfActiveHit != nil {
		s.markTermHits(low, avPDFTerms, s.pdfActiveHit)
	}
	if s.elfHit != nil {
		s.markTermHits(low, avELFterms, s.elfHit)
	}
	if s.kind == "pdf" {
		s.scanURLs(window, windowStart, windowEnd, final)
	}
	if s.kind != "pe" && s.kind != "zip" && s.kind != "text" {
		s.scanEmbeddedPE(window, windowStart)
	}
}

func (s *avStream) scanURLs(window []byte, windowStart, windowEnd uint64, final bool) {
	if s.urlCount >= avURLFindingLimit {
		return
	}
	matches := avURL.FindAllSubmatchIndex(window, avURLFindingLimit)
	for _, m := range matches {
		if s.urlCount >= avURLFindingLimit {
			break
		}
		start := windowStart + uint64(m[0])
		end := windowStart + uint64(m[1])
		// A match touching the end of a non-final window may continue in the
		// next chunk; wait until it is complete so the host is not truncated.
		if !final && end == windowEnd {
			continue
		}
		if s.urlStarts != nil && s.urlStarts[start] {
			continue
		}
		if s.urlStarts == nil {
			s.urlStarts = map[uint64]bool{}
		}
		s.urlStarts[start] = true
		s.urlCount++
		s.urlHosts = append(s.urlHosts, strings.ToLower(string(window[m[2]:m[3]])))
	}
}

func (s *avStream) scanEmbeddedPE(window []byte, windowStart uint64) {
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
		if off > 0 && off < avEmbeddedPEOffsetLimit && pos+off+4 <= len(window) && bytes.Equal(window[pos+off:pos+off+4], []byte("PE\x00\x00")) {
			s.run.add("medium", "EMBEDDED_PE_SIGNATURE", s.name, fmt.Sprintf(tr("Смещение %d"), windowStart+uint64(pos)), "review", 25)
		}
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
		if s.context {
			s.finishTailContext()
		}
		if s.kind == "pdf" {
			s.scanURLs(s.buf[:s.tailLen], s.pos-uint64(s.tailLen), s.pos, true)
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
