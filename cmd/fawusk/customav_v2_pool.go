package main

import "sync"

// Bounded sample-buffer pooling for CustomAV v2. Large files borrow a 16 MiB
// sample buffer once and return it at Close, so repeated scans of a tree or
// archive do not pay for repeated geometric growth to 16 MiB.
var avSamplePool = sync.Pool{
	New: func() any { return make([]byte, 0, avSampleLimit) },
}

func avBorrowSample() []byte {
	if v := avSamplePool.Get(); v != nil {
		return v.([]byte)[:0]
	}
	return make([]byte, 0, avSampleLimit)
}

func avReturnSample(b []byte) {
	if cap(b) == avSampleLimit {
		avSamplePool.Put(b[:0])
	}
}

// appendSampleV2 copies at most avSampleLimit bytes into w.sample and returns
// how many bytes of p were stored. Small files grow modestly; once more than
// 1 MiB is needed, a pooled full-size sample buffer is borrowed.
func (w *avWriter) appendSampleV2(p []byte) int {
	if len(p) == 0 || len(w.sample) >= avSampleLimit {
		return 0
	}
	take := min(avSampleLimit-len(w.sample), len(p))
	need := len(w.sample) + take
	if need > cap(w.sample) {
		if need > 1<<20 {
			nb := avBorrowSample()
			nb = append(nb, w.sample...)
			w.sample = nb
		} else {
			newCap := cap(w.sample) * 2
			if newCap < 4096 {
				newCap = 4096
			}
			if newCap > 1<<20 {
				newCap = 1 << 20
			}
			if newCap < need {
				newCap = need
			}
			nb := make([]byte, len(w.sample), newCap)
			copy(nb, w.sample)
			w.sample = nb
		}
	}
	w.sample = append(w.sample, p[:take]...)
	return take
}

func (w *avWriter) releaseSampleV2() {
	avReturnSample(w.sample)
	w.sample = nil
}

// ensureStreamMatchers compiles the Aho-Corasick matcher for "contains"
// signatures and records the regex-signature indices once per run. Very large
// contains patterns (or a database over the compact AC budget) fall back to
// the bounded window bytes.Contains path.
func (a *avRun) ensureStreamMatchers() {
	if a.matchersReady {
		return
	}
	a.matchersReady = true
	const maxACBytes = 128 << 10
	total := 0
	var pats [][]byte
	var ids []int32
	for i := range a.signatures {
		sig := &a.signatures[i]
		switch sig.Type {
		case "contains":
			if len(sig.Pattern) <= 4096 && total+len(sig.Pattern) <= maxACBytes {
				pats = append(pats, sig.Pattern)
				ids = append(ids, int32(i))
				total += len(sig.Pattern)
			} else {
				a.slowContains = append(a.slowContains, i)
			}
		case "regex":
			a.regexSigs = append(a.regexSigs, i)
		}
	}
	if len(pats) > 0 {
		a.containsAC = avBuildAC(pats, ids)
	}
}
