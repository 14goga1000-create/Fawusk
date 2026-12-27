package main

import (
	"engine/v2/internal/clix"
	"engine/v2/internal/encode"
	"engine/v2/internal/fmtx"
	"engine/v2/internal/iox"
	"engine/v2/internal/timex"

	"engine/v2/archive"
)

func cmdList(args []string, stdout, stderr iox.Writer) int {
	fs := clix.NewFlagSet("list", clix.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) != 1 {
		fmtx.Fprintln(stderr, "fawarc: usage: list <archive>")
		return 2
	}
	arc, err := archive.Open(pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	defer arc.Close()
	var total uint64
	for _, e := range arc.Entries() {
		total += e.Size
		typ := "f"
		sha := encode.HexEncode(e.SHA256[:])
		if e.IsDir {
			typ = "d"
			sha = "-"
		}
		mt := "-"
		if !e.ModTime.IsZero() {
			mt = e.ModTime.UTC().Format(timex.RFC3339)
		}
		fmtx.Fprintf(stdout, "%s\t%04o\t%d\t%s\t%s\t%s\n", typ, uint32(e.Mode.Perm()), e.Size, mt, sha, e.Path)
	}
	fmtx.Fprintf(stdout, "FAWARC01 entries=%d total_data=%d\n", len(arc.Entries()), total)
	return 0
}

func cmdVerify(args []string, stdout, stderr iox.Writer) int {
	fs := clix.NewFlagSet("verify", clix.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) != 1 {
		fmtx.Fprintln(stderr, "fawarc: usage: verify <archive>")
		return 2
	}
	arc, err := archive.Open(pos[0])
	if err != nil {
		return fail(stderr, err)
	}
	defer arc.Close()
	if err := arc.Verify(); err != nil {
		return fail(stderr, err)
	}
	var total uint64
	for _, e := range arc.Entries() {
		total += e.Size
	}
	fmtx.Fprintf(stdout, "OK entries=%d total_data=%d\n", len(arc.Entries()), total)
	return 0
}
