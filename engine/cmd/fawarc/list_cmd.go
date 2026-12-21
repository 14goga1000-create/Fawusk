package main

import (
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"time"

	"engine/archive"
)

func cmdList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) != 1 {
		fmt.Fprintln(stderr, "fawarc: usage: list <archive>")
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
		sha := hex.EncodeToString(e.SHA256[:])
		if e.IsDir {
			typ = "d"
			sha = "-"
		}
		mt := "-"
		if !e.ModTime.IsZero() {
			mt = e.ModTime.UTC().Format(time.RFC3339)
		}
		fmt.Fprintf(stdout, "%s\t%04o\t%d\t%s\t%s\t%s\n", typ, uint32(e.Mode.Perm()), e.Size, mt, sha, e.Path)
	}
	fmt.Fprintf(stdout, "FAWARC01 entries=%d total_data=%d\n", len(arc.Entries()), total)
	return 0
}

func cmdVerify(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pos := fs.Args()
	if len(pos) != 1 {
		fmt.Fprintln(stderr, "fawarc: usage: verify <archive>")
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
	fmt.Fprintf(stdout, "OK entries=%d total_data=%d\n", len(arc.Entries()), total)
	return 0
}
