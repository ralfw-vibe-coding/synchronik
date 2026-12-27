package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"synchronik/internal/engine"
)

// conflictsJSON prints the next decision per file for each folder.
func conflictsJSON(ctx context.Context, eng engine.Engine, dirs []string, stdout, stderr io.Writer) int {
	type folder struct {
		Repo      string            `json:"repo"`
		Conflicts []engine.Conflict `json:"conflicts"`
	}
	out := []folder{}
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		list, err := eng.ConflictList(ctx, abs)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
			code = 1
			continue
		}
		if list == nil {
			list = []engine.Conflict{}
		}
		out = append(out, folder{Repo: abs, Conflicts: list})
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return 1
	}
	return code
}

func cmdResolve(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk resolve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	keep := fs.String("keep", "", "accepted, other or both")
	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 2 || (*keep != engine.KeepAccepted && *keep != engine.KeepOther && *keep != engine.KeepBoth) {
		fmt.Fprintln(stderr, "usage: synk resolve <folder> <file> --keep accepted|other|both")
		return 2
	}
	dirs, err := folders(profile, []string{fs.Arg(0)})
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	dir, err := filepath.Abs(dirs[0])
	if err != nil {
		dir = dirs[0]
	}
	file := filepath.ToSlash(fs.Arg(1))
	if rel, err := filepath.Rel(dir, fs.Arg(1)); err == nil && filepath.IsAbs(fs.Arg(1)) {
		file = filepath.ToSlash(rel)
	}
	if err := newEngine().ResolveConflict(ctx, dir, file, *keep); err != nil {
		fmt.Fprintf(stderr, "synk: %s: %v\n", dir, err)
		return 1
	}
	fmt.Fprintf(stdout, "%s: %s resolved (kept: %s); the next sync sends it\n", dir, file, *keep)
	return 0
}

// reorderFlags moves flags in front of the positional arguments, so
// "synk resolve <folder> <file> --keep other" works as well. A flag that takes a
// value (every flag of fs that is not a bool) keeps its value with it; "--" ends
// the flags.
func reorderFlags(fs *flag.FlagSet, args []string) []string {
	var flags, rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			rest = append(rest, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && takesValue(fs, name) && i+1 < len(args) {
				flags = append(flags, args[i+1])
				i++
			}
			continue
		}
		rest = append(rest, a)
	}
	return append(flags, rest...)
}

// takesValue says whether the flag needs a value after it ("--to <path>"), unlike
// a switch ("--json").
func takesValue(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(name)
	if f == nil {
		return false
	}
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return !(ok && b.IsBoolFlag())
}
