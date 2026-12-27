package main

import (
	"flag"
	"io"
	"reflect"
	"testing"
)

// Flags may come after the positional arguments, also flags with a value; the value
// must not end up among the positional arguments (a path may contain spaces).
func TestReorderFlags(t *testing.T) {
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	version := fs.String("version", "", "")
	to := fs.String("to", "", "")
	asJSON := fs.Bool("json", false, "")
	args := []string{"Marketing", "Angebote/a b.md", "--version", "abc1234", "--json", "--to", "/tmp/x y/a b (2026).md"}
	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		t.Fatal(err)
	}
	if *version != "abc1234" || *to != "/tmp/x y/a b (2026).md" || !*asJSON {
		t.Fatalf("version=%q to=%q json=%v", *version, *to, *asJSON)
	}
	if got := fs.Args(); !reflect.DeepEqual(got, []string{"Marketing", "Angebote/a b.md"}) {
		t.Fatalf("args = %q", got)
	}

	fs2 := flag.NewFlagSet("y", flag.ContinueOnError)
	keep := fs2.String("keep", "", "")
	if err := fs2.Parse(reorderFlags(fs2, []string{"F", "--keep=other", "--", "-odd name"})); err != nil {
		t.Fatal(err)
	}
	if *keep != "other" || !reflect.DeepEqual(fs2.Args(), []string{"F", "-odd name"}) {
		t.Fatalf("keep=%q args=%q", *keep, fs2.Args())
	}
}
