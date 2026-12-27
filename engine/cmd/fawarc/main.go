package main

import (
	"engine/v2/internal/fmtx"
	"engine/v2/internal/iox"
	"engine/v2/internal/strx"
	"engine/v2/internal/sys"

	"engine/v2/archive"
)

const cliVersion = "0.2.0"

func main() { sys.Exit(run(sys.Args[1:], sys.Stdout, sys.Stderr)) }

func run(args []string, stdout, stderr iox.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "version":
		fmtx.Fprintf(stdout, "fawarc %s (%s v%d)\n", cliVersion, archive.FormatName, archive.FormatVersion)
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
		fmtx.Fprintf(stderr, "fawarc: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

func fail(stderr iox.Writer, err error) int {
	msg := err.Error()
	if strx.HasPrefix(msg, "fawarc: ") {
		fmtx.Fprintln(stderr, msg)
	} else {
		fmtx.Fprintf(stderr, "fawarc: %v\n", err)
	}
	return 1
}

func usage(w iox.Writer) {
	fmtx.Fprint(w, `Usage: fawarc <command> [options] [args]
  pack [-level fast|balanced|best] [-block-size N] [-workers N] <archive> <path>...
  unpack [-overwrite] <archive> <dir>
  extract [-overwrite] [-name P]... [-prefix P]... [-dir D]... <archive> <dir>
  list <archive>
  verify <archive>
  version
Options must precede positional arguments. Paths in the archive are relative, clean and slash-separated.
`)
}
