package av

import "engine/v2/internal/bytex"

type sigStreamState struct {
	hits    []bool
	carry   []byte
	window  []byte
	overlap int
	active  bool
}

func newSigStream(db *SignatureDB) *sigStreamState {
	st := &sigStreamState{hits: make([]bool, len(db.entries)), overlap: 64 << 10}
	for i := range db.entries {
		e := &db.entries[i]
		switch e.sig.Type {
		case "contains":
			st.active = true
			if len(e.pat)-1 > st.overlap {
				st.overlap = len(e.pat) - 1
			}
		case "regex":
			st.active = true
		}
	}
	if !st.active {
		return st
	}
	if st.overlap > 1<<20 {
		st.overlap = 1 << 20
	}
	st.carry = make([]byte, 0, st.overlap)
	return st
}

func (st *sigStreamState) feed(db *SignatureDB, chunk []byte) {
	if !st.active || len(chunk) == 0 {
		return
	}
	st.window = st.window[:0]
	st.window = append(st.window, st.carry...)
	st.window = append(st.window, chunk...)
	window := st.window
	allHit := true
	for i := range db.entries {
		if st.hits[i] {
			continue
		}
		e := &db.entries[i]
		switch e.sig.Type {
		case "contains":
			if bytex.Contains(window, e.pat) {
				st.hits[i] = true
			} else {
				allHit = false
			}
		case "regex":
			if e.re != nil && e.re.match(window) {
				st.hits[i] = true
			} else {
				allHit = false
			}
		default:
			allHit = false
		}
	}
	if st.overlap > 0 && !allHit {
		keep := st.overlap
		if keep > len(window) {
			keep = len(window)
		}
		st.carry = append(st.carry[:0], window[len(window)-keep:]...)
	}
	if allHit {
		st.carry = st.carry[:0]
	}
}
