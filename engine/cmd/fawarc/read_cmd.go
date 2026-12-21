package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"engine/archive"
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func cmdUnpack(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("unpack", flag.ContinueOnError)
	fs.SetOutput(stderr)
	overwrite := fs.Bool("overwrite", false, "overwrite existing files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) != 2 {
		fmt.Fprintln(stderr, "fawarc: usage: unpack [-overwrite] <archive> <dir>")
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
	fmt.Fprintf(stdout, "extracted %d entries to %s\n", len(arc.Entries()), pos[1])
	return 0
}

func cmdExtract(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("extract", flag.ContinueOnError)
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
		fmt.Fprintln(stderr, "fawarc: usage: extract [-overwrite] [-name P]... [-prefix P]... [-dir D]... <archive> <dir>")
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
	fmt.Fprintf(stdout, "extracted %d entries to %s\n", n, pos[1])
	return 0
}
