package pattern

type op uint8

const (
	opChar op = iota
	opSplit
	opJmp
	opAssert
	opMatch
)

type inst struct {
	op     op
	out    int32
	out1   int32
	anchor anchorKind
	cls    charClass
}

type outRef struct {
	pc   int32
	slot uint8
}

type frag struct {
	start int32
	outs  []outRef
}

const maxStates = 8192

type compiler struct {
	prog []inst
}

func (c *compiler) add(in inst) (int32, error) {
	if len(c.prog) >= maxStates {
		return 0, &Error{Msg: "pattern too complex: state limit exceeded"}
	}
	idx := int32(len(c.prog))
	c.prog = append(c.prog, in)
	return idx, nil
}

func (c *compiler) patch(outs []outRef, target int32) {
	for _, o := range outs {
		if o.slot == 0 {
			c.prog[o.pc].out = target
		} else {
			c.prog[o.pc].out1 = target
		}
	}
}

func (c *compiler) compileEmpty() (frag, error) {
	pc, err := c.add(inst{op: opJmp, out: -1})
	if err != nil {
		return frag{}, err
	}
	return frag{start: pc, outs: []outRef{{pc: pc, slot: 0}}}, nil
}

func (c *compiler) compile(n node) (frag, error) {
	switch n.kind {
	case nEmpty:
		return c.compileEmpty()
	case nClass:
		pc, err := c.add(inst{op: opChar, out: -1, cls: n.cls})
		if err != nil {
			return frag{}, err
		}
		return frag{start: pc, outs: []outRef{{pc: pc, slot: 0}}}, nil
	case nAnchor:
		pc, err := c.add(inst{op: opAssert, out: -1, anchor: n.anchor})
		if err != nil {
			return frag{}, err
		}
		return frag{start: pc, outs: []outRef{{pc: pc, slot: 0}}}, nil
	case nConcat:
		if len(n.kids) == 0 {
			return c.compileEmpty()
		}
		acc, err := c.compile(n.kids[0])
		if err != nil {
			return frag{}, err
		}
		for i := 1; i < len(n.kids); i++ {
			next, err := c.compile(n.kids[i])
			if err != nil {
				return frag{}, err
			}
			c.patch(acc.outs, next.start)
			acc.outs = next.outs
		}
		return acc, nil
	case nAlt:
		if len(n.kids) == 0 {
			return c.compileEmpty()
		}
		acc, err := c.compile(n.kids[0])
		if err != nil {
			return frag{}, err
		}
		for i := 1; i < len(n.kids); i++ {
			alt, err := c.compile(n.kids[i])
			if err != nil {
				return frag{}, err
			}
			sp, err := c.add(inst{op: opSplit, out: acc.start, out1: alt.start})
			if err != nil {
				return frag{}, err
			}
			merged := make([]outRef, 0, len(acc.outs)+len(alt.outs))
			merged = append(merged, acc.outs...)
			merged = append(merged, alt.outs...)
			acc = frag{start: sp, outs: merged}
		}
		return acc, nil
	case nRepeat:
		return c.compileRepeat(n)
	case nGroup:
		if n.sub == nil {
			return c.compileEmpty()
		}
		return c.compile(*n.sub)
	}
	return frag{}, &Error{Msg: "internal: unknown node"}
}

func (c *compiler) compileRepeat(n node) (frag, error) {
	if n.sub == nil {
		return c.compileEmpty()
	}
	if n.min == 0 && n.max == 0 {
		return c.compileEmpty()
	}
	var acc frag
	has := false
	appendFrag := func(f frag) {
		if !has {
			acc = f
			has = true
			return
		}
		c.patch(acc.outs, f.start)
		acc.outs = f.outs
	}
	for i := 0; i < n.min; i++ {
		f, err := c.compile(*n.sub)
		if err != nil {
			return frag{}, err
		}
		appendFrag(f)
	}
	if n.max == -1 {
		star, err := c.compile(*n.sub)
		if err != nil {
			return frag{}, err
		}
		sp, err := c.add(inst{op: opSplit, out: star.start, out1: -1})
		if err != nil {
			return frag{}, err
		}
		c.patch(star.outs, sp)
		st := frag{start: sp, outs: []outRef{{pc: sp, slot: 1}}}
		if has {
			c.patch(acc.outs, st.start)
			acc.outs = st.outs
		} else {
			acc = st
			has = true
		}
	} else {
		for i := n.min; i < n.max; i++ {
			f, err := c.compile(*n.sub)
			if err != nil {
				return frag{}, err
			}
			sp, err := c.add(inst{op: opSplit, out: f.start, out1: -1})
			if err != nil {
				return frag{}, err
			}
			outs := make([]outRef, 0, len(f.outs)+1)
			outs = append(outs, f.outs...)
			outs = append(outs, outRef{pc: sp, slot: 1})
			opt := frag{start: sp, outs: outs}
			if has {
				c.patch(acc.outs, opt.start)
				acc.outs = opt.outs
			} else {
				acc = opt
				has = true
			}
		}
	}
	if !has {
		return c.compileEmpty()
	}
	return acc, nil
}
