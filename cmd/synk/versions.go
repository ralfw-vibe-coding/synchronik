package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"synchronik/internal/engine"
)

// folderAndFile resolves the folder argument (registered folder) and a file given relative
// to it or as an absolute path inside it.
func folderAndFile(profile, folder, file string) (dir, rel string, err error) {
	dirs, err := folders(profile, []string{folder})
	if err != nil {
		return "", "", err
	}
	if dir, err = filepath.Abs(dirs[0]); err != nil {
		dir = dirs[0]
	}
	rel = filepath.ToSlash(file)
	if filepath.IsAbs(file) {
		r, err := filepath.Rel(dir, file)
		if err != nil {
			return "", "", err
		}
		rel = filepath.ToSlash(r)
	}
	return dir, rel, nil
}

func cmdVersions(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk versions", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() < 1 || fs.NArg() > 2 {
		fmt.Fprintln(stderr, "usage: synk versions <folder> [<file>] [--json]")
		return 2
	}
	file := ""
	if fs.NArg() == 2 {
		file = fs.Arg(1)
	}
	dir, rel, err := folderAndFile(profile, fs.Arg(0), file)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")

	if file == "" {
		l, err := eng.Files(ctx, dir)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", dir, err)
			return 1
		}
		if *asJSON {
			_ = enc.Encode(l)
			return 0
		}
		fmt.Fprintf(stdout, "%s: %d files\n", dir, len(l.Files))
		if len(l.Deleted) > 0 {
			fmt.Fprintf(stdout, "deleted (can be restored):\n")
			for _, d := range l.Deleted {
				fmt.Fprintf(stdout, "  %s  (%s, %s)\n", d.Path, d.Author, d.Time.Local().Format("2006-01-02 15:04"))
			}
		}
		return 0
	}

	vs, err := eng.Versions(ctx, dir, rel)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %s: %v\n", dir, err)
		return 1
	}
	if *asJSON {
		_ = enc.Encode(vs)
		return 0
	}
	if len(vs) == 0 {
		fmt.Fprintf(stdout, "%s: no versions of %s\n", dir, rel)
		return 0
	}
	for _, v := range vs {
		mark := " "
		if v.Current {
			mark = "*"
		}
		what := v.Change
		if v.From != "" {
			what += " from " + v.From
		}
		fmt.Fprintf(stdout, "%s %s  %s  %-10s %s  %s\n", mark, v.Commit[:10], v.Time.Local().Format("2006-01-02 15:04"), what, v.Author, v.Path)
	}
	return 0
}

func cmdRestore(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk restore", flag.ContinueOnError)
	fs.SetOutput(stderr)
	commit := fs.String("version", "", "commit of the version (from \"synk versions\")")
	to := fs.String("to", "", "only write the version to this path")
	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 2 || *commit == "" {
		fmt.Fprintln(stderr, "usage: synk restore <folder> <file> --version <commit> [--to <path>]")
		return 2
	}
	dir, rel, err := folderAndFile(profile, fs.Arg(0), fs.Arg(1))
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	if *to != "" {
		out, err := filepath.Abs(*to)
		if err != nil {
			out = *to
		}
		if err := eng.ExportVersion(ctx, dir, rel, *commit, out); err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", dir, err)
			return 1
		}
		fmt.Fprintf(stdout, "%s: version %s of %s written to %s\n", dir, *commit, rel, out)
		return 0
	}
	v, err := eng.RestoreVersion(ctx, dir, rel, *commit)
	if err != nil {
		if err == engine.ErrBusy {
			fmt.Fprintf(stderr, "synk: %s: busy (a sync is running); try again in a moment\n", dir)
			return 1
		}
		fmt.Fprintf(stderr, "synk: %s: %v\n", dir, err)
		return 1
	}
	if v.Current {
		fmt.Fprintf(stdout, "%s: %s already is this version\n", dir, rel)
		return 0
	}
	fmt.Fprintf(stdout, "%s: %s restored (version of %s by %s); the next sync sends it\n", dir, rel, v.Time.Local().Format("2006-01-02 15:04"), v.Author)
	return 0
}
