package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
)

// Same CustomAV pipeline as the GUI; no separate detector or shell command.
//
// Ordinary JSON export stays the default. With --report-encrypted the same
// report JSON is sealed into a FAWSEC1 envelope (.fawsec) using
// FAWUSK_REPORT_PASSWORD or one password line from --report-password-stdin.
func runAVCLI(args []string) int {
	opts, err := parseAVCLIArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Fawusk:", err)
		fmt.Fprintln(os.Stderr, avCLIUsage)
		return 64
	}
	var password []byte
	if opts.encrypted {
		password, err = readAVReportPassword(opts.passwordStdin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Fawusk:", err)
			fmt.Fprintln(os.Stderr, avCLIUsage)
			return 64
		}
		defer clear(password)
	}
	r := scanSecurity(context.Background(), opts.archive, nil)
	var b []byte
	if opts.encrypted {
		b, err = sealAVReport(&r, password)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Fawusk:", avReportCLIError(err))
			return 3
		}
	} else {
		b, err = json.MarshalIndent(r, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "Fawusk:", err)
			return 3
		}
		b = append(b, '\n')
	}
	if opts.reportPath != "" {
		f, e := os.OpenFile(opts.reportPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			return 3
		}
		_, e = f.Write(b)
		ce := f.Close()
		if e == nil {
			e = ce
		}
		if e != nil {
			_ = os.Remove(opts.reportPath)
			fmt.Fprintln(os.Stderr, e)
			return 3
		}
	} else {
		if _, e := os.Stdout.Write(b); e != nil {
			fmt.Fprintln(os.Stderr, e)
			return 3
		}
	}
	if r.blocked() {
		return 2
	}
	if !r.Complete {
		return 3
	}
	return 0
}
