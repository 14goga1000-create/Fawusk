package clix

import (
	"bytes"
	"testing"
)

type listFlag []string

func (l *listFlag) String() string { return "list" }
func (l *listFlag) Set(v string) error {
	*l = append(*l, v)
	return nil
}

func TestFlagSetSubset(t *testing.T) {
	var out bytes.Buffer
	fs := NewFlagSet("demo", ContinueOnError)
	fs.SetOutput(&out)
	level := fs.String("level", "balanced", "level")
	workers := fs.Int("workers", 2, "workers")
	overwrite := fs.Bool("overwrite", false, "overwrite")
	var names listFlag
	fs.Var(&names, "name", "name")
	err := fs.Parse([]string{"-level", "best", "-workers", "4", "-overwrite", "-name", "a", "-name", "b", "pos"})
	if err != nil {
		t.Fatal(err)
	}
	if *level != "best" || *workers != 4 || !*overwrite || len(names) != 2 || names[0] != "a" || names[1] != "b" {
		t.Fatalf("parsed values: %q %d %v %v", *level, *workers, *overwrite, names)
	}
	if args := fs.Args(); len(args) != 1 || args[0] != "pos" {
		t.Fatalf("args = %v", args)
	}
	if err := fs.Parse([]string{"-badflag"}); err == nil {
		t.Fatalf("expected parse error for unknown flag")
	}
}
