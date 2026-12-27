package main

import (
	"engine/v2/internal/clix"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/iox"
	"engine/v2/internal/strx"

	"engine/v2/archive"
)

type stringList []string

func (s *stringList) String() string { return strx.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func cmdUnpack(args []string, stdout, stderr iox.Writer) int {
	fs := clix.NewFlagSet("unpack", clix.ContinueOnError)
	fs.SetOutput(stderr)
	overwrite := fs.Bool("overwrite", false, "overwrite existing files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) != 2 {
		fmtx.Fprintln(stderr, "fawarc: usage: unpack [-overwrite] <archive> <dir>")
		return 2
	}
	arc, err := archive.Open(pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	defer arc.Close()
	if err := arc.ExtractTo(pos[1], archive.ExtractOptions{Overwrite: *overwrite}); err != nil {
		return fail(stderr, err)
	}
	fmtx.Fprintf(stdout, "extracted %d entries to %s\n", len(arc.Entries()), pos[1])
	return 0
}

func cmdExtract(args []string, stdout, stderr iox.Writer) int {
	fs := clix.NewFlagSet("extract", clix.ContinueOnError)
	fs.SetOutput(stderr)
	overwrite := fs.Bool("overwrite", false, "overwrite existing files")
	var names, prefixes, dirs stringList
	fs.Var(&names, "name", "exact archive path (repeatable)")
	fs.Var(&prefixes, "prefix", "path prefix (repeatable)")
	fs.Var(&dirs, "dir", "directory and descendants (repeatable)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) != 2 || len(names)+len(prefixes)+len(dirs) == 0 {
		fmtx.Fprintln(stderr, "fawarc: usage: extract [-overwrite] [-name P]... [-prefix P]... [-dir D]... <archive> <dir>")
		return 2
	}
	arc, err := archive.Open(pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	defer arc.Close()
	sel := archive.Selector{Names: names, Prefixes: prefixes, Dirs: dirs}
	if err := arc.ExtractTo(pos[1], archive.ExtractOptions{Selector: sel, Overwrite: *overwrite}); err != nil {
		return fail(stderr, err)
	}
	n := 0
	for _, e := range arc.Entries() {
		if sel.Match(e) {
			n++
		}
	}
	fmtx.Fprintf(stdout, "extracted %d entries to %s\n", n, pos[1])
	return 0
}
