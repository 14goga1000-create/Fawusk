package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"engine/archive"
)

const cliVersion = "0.2.0"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintf(stdout, "fawarc %s (%s v%d)\n", cliVersion, archive.FormatName, archive.FormatVersion)
		return 0
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	case "pack":
		return cmdPack(args[1:], stdout, stderr)
	case "unpack":
		return cmdUnpack(args[1:], stdout, stderr)
	case "extract":
		return cmdExtract(args[1:], stdout, stderr)
	case "list":
		return cmdList(args[1:], stdout, stderr)
	case "verify":
		return cmdVerify(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "fawarc: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

func fail(stderr io.Writer, err error) int {
	msg := err.Error()
	if strings.HasPrefix(msg, "fawarc: ") {
		fmt.Fprintln(stderr, msg)
	} else {
		fmt.Fprintf(stderr, "fawarc: %v\n", err)
	}
	return 1
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage: fawarc <command> [options] [args]
  pack [-level fast|balanced|best] [-block-size N] [-workers N] <archive> <path>...
  unpack [-overwrite] <archive> <dir>
  extract [-overwrite] [-name P]... [-prefix P]... [-dir D]... <archive> <dir>
  list <archive>
  verify <archive>
  version
Options must precede positional arguments. Paths in the archive are relative, clean and slash-separated.
`)
}
