package pattern

// buildLead computes the set of bytes that can begin a match. It ignores
// assertions (conservative over-approximation) and disables the filter when an
// empty match is reachable.
func (r *Regexp) buildLead() {
	if r == nil || len(r.prog) == 0 || r.start < 0 || int(r.start) >= len(r.prog) {
		return
	}
	seen := make([]bool, len(r.prog))
	stack := []int32{r.start}
	var lead charClass
	for len(stack) > 0 {
		pc := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if pc < 0 || int(pc) >= len(r.prog) || seen[pc] {
			continue
		}
		seen[pc] = true
		in := r.prog[pc]
		switch in.op {
		case opMatch:
			return
		case opSplit:
			stack = append(stack, in.out, in.out1)
		case opJmp, opAssert:
			stack = append(stack, in.out)
		case opChar:
			for i := 0; i < 4; i++ {
				lead[i] |= in.cls[i]
			}
		}
	}
	r.lead = lead
	r.leadOK = true
}
