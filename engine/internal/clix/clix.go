package clix

import "flag"

// Stdlib-backed CLI flag seam (compatible subset used by fawarc). A later
// zero-import parser can replace this while keeping the method set.

type ErrorHandling = flag.ErrorHandling

const ContinueOnError = flag.ContinueOnError

type FlagSet struct {
	*flag.FlagSet
}

func NewFlagSet(name string, errorHandling ErrorHandling) *FlagSet {
	return &FlagSet{FlagSet: flag.NewFlagSet(name, errorHandling)}
}
