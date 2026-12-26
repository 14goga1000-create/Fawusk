package pattern

func isWordAt(data []byte, i int) bool {
	if i < 0 || i >= len(data) {
		return false
	}
	c := data[i]
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func assertMatch(a anchorKind, data []byte, pos int) bool {
	switch a {
	case ancBeginText:
		return pos == 0
	case ancEndText:
		return pos == len(data)
	case ancBeginLine:
		return pos == 0 || data[pos-1] == '\n'
	case ancEndLine:
		return pos == len(data) || data[pos] == '\n'
	case ancWordBoundary:
		return isWordAt(data, pos-1) != isWordAt(data, pos)
	case ancNotWordBoundary:
		return isWordAt(data, pos-1) == isWordAt(data, pos)
	}
	return false
}

func nextGen(seen []uint32, gen uint32) uint32 {
	gen++
	if gen == 0 {
		for i := range seen {
			seen[i] = 0
		}
		gen = 1
	}
	return gen
}

// addThread adds the epsilon closure of pc at data position pos into list.
// seen/gen deduplicate states at the same position across all threads.
func addThread(prog []inst, list *[]int32, pc int32, pos int, data []byte, seen []uint32, gen uint32, stack []int32) ([]int32, bool) {
	stack = append(stack, pc)
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if x < 0 || int(x) >= len(prog) {
			continue
		}
		if seen[x] == gen {
			continue
		}
		seen[x] = gen
		in := &prog[x]
		switch in.op {
		case opJmp:
			stack = append(stack, in.out)
		case opSplit:
			stack = append(stack, in.out, in.out1)
		case opAssert:
			if assertMatch(in.anchor, data, pos) {
				stack = append(stack, in.out)
			}
		case opChar:
			*list = append(*list, x)
		case opMatch:
			return stack, true
		}
	}
	return stack, false
}
