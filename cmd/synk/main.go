// Command synk is the sync engine of Synchronik.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"synchronik/internal/config"
	"synchronik/internal/engine"
	"synchronik/internal/git"
	"synchronik/internal/state"
)

// version is set at build time via -ldflags "-X main.version=…".
var version = "dev"

const usage = `synk – Synchronik sync engine

Usage:
  synk [--profile <name>] <command> [arguments]

Commands:
  add [--full-history] [--user-name <name>] [--user-email <email>] <url> <folder>
              Clone a repository into a new, empty folder and register it
  sync [<folder>...]
              Run one sync pass for the given folders, or for all registered
              folders of the profile. Exit code 0 only if all are synced.
  conflicts [<folder>...]
              List open conflicted copies, grouped by original file. A conflict
              is resolved when its copy is deleted or renamed.
  deletions [--confirm | --revert] [<folder>...]
              List deletions held back because too many files were deleted at
              once. --confirm commits them (the next sync sends them to the
              server), --revert restores the files.
  version     Show synk and git versions and check requirements
  help        Show this help

Environment:
  SYNK_PROFILE   Profile to use (default "default")
  SYNK_HOME      Configuration directory (default: OS user config dir/synchronik)
`

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// run is main without process globals, so it can be tested.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	profile := fs.String("profile", envOr("SYNK_PROFILE", "default"), "profile name")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if fs.NArg() == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch cmd := fs.Arg(0); cmd {
	case "add":
		return cmdAdd(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "sync":
		return cmdSync(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "conflicts":
		return cmdConflicts(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "deletions":
		return cmdDeletions(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "version":
		return cmdVersion(ctx, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "synk: unknown command %q\n\n%s", cmd, usage)
		return 2
	}
}

func cmdVersion(ctx context.Context, stdout, stderr io.Writer) int {
	fmt.Fprintf(stdout, "synk %s\n", version)
	v, err := git.Git{}.Version(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "git: not found or not working: %v\n", err)
		return 1
	}
	if !v.AtLeast(git.MinVersion) {
		fmt.Fprintf(stdout, "git %s (too old, %s or newer required)\n", v, git.MinVersion)
		return 1
	}
	fmt.Fprintf(stdout, "git %s (ok)\n", v)
	return 0
}

func cmdAdd(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	userName := fs.String("user-name", "", "author name for commits in this folder")
	userEmail := fs.String("user-email", "", "author email for commits in this folder")
	fullHistory := fs.Bool("full-history", false, "keep all versions of text files locally (default: only what is needed)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 2 {
		fmt.Fprintln(stderr, "usage: synk add [--full-history] [--user-name <name>] [--user-email <email>] <url> <folder>")
		return 2
	}
	profDir, err := profileDir(profile)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	if err := checkGit(ctx); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	remote := fs.Arg(0)
	if _, err := os.Stat(remote); err == nil { // a local path, not a URL
		if abs, err := filepath.Abs(remote); err == nil {
			remote = abs
		}
	}
	dir, err := engine.New(git.Git{}, version).Add(ctx, engine.AddOptions{
		Remote: remote, Dir: fs.Arg(1), Profile: profile,
		UserName: *userName, UserEmail: *userEmail, FullHistory: *fullHistory,
	})
	if err != nil {
		fmt.Fprintf(stderr, "synk: add failed: %v\n", err)
		return 1
	}
	cfg, err := config.Load(profDir)
	if err == nil {
		cfg.AddRepo(config.Repo{Path: dir, Remote: remote})
		err = config.Save(profDir, cfg)
	}
	if err != nil {
		fmt.Fprintf(stderr, "synk: cloned to %s, but could not register it in profile %q: %v\n", dir, profile, err)
		return 1
	}
	fmt.Fprintf(stdout, "added %s (profile %q)\n", dir, profile)
	return 0
}

// folders returns the folders given on the command line, or all folders of the profile.
func folders(profile string, args []string) ([]string, error) {
	if len(args) > 0 {
		return args, nil
	}
	profDir, err := profileDir(profile)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(profDir)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, r := range cfg.Repos {
		dirs = append(dirs, r.Path)
	}
	if len(dirs) == 0 {
		return nil, fmt.Errorf("no folders registered in profile %q; use \"synk add\"", profile)
	}
	return dirs, nil
}

func cmdSync(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	dirs, err := folders(profile, args)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	if err := checkGit(ctx); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := engine.New(git.Git{}, version)
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		r := eng.Sync(ctx, abs)
		printResult(stdout, abs, r)
		if r.Status != state.Synced {
			code = 1
		}
	}
	return code
}

func cmdConflicts(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	dirs, err := folders(profile, args)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := engine.New(git.Git{}, version)
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		open, err := eng.Conflicts(ctx, abs)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
			code = 1
			continue
		}
		n := 0
		for _, c := range open {
			n += len(c)
		}
		if n == 0 {
			fmt.Fprintf(stdout, "%s: no open conflicts\n", abs)
			continue
		}
		fmt.Fprintf(stdout, "%s: %d open conflicted %s\n", abs, n, plural(n, "copy", "copies"))
		origs := make([]string, 0, len(open))
		for o := range open {
			origs = append(origs, o)
		}
		sort.Strings(origs)
		for _, o := range origs {
			fmt.Fprintf(stdout, "  %s\n", o)
			for _, c := range open[o] {
				fmt.Fprintf(stdout, "    %s\n", c)
			}
		}
	}
	return code
}

func cmdDeletions(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk deletions", flag.ContinueOnError)
	fs.SetOutput(stderr)
	confirm := fs.Bool("confirm", false, "commit the held-back deletions")
	revert := fs.Bool("revert", false, "restore the deleted files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *confirm && *revert {
		fmt.Fprintln(stderr, "synk: use either --confirm or --revert")
		return 2
	}
	dirs, err := folders(profile, fs.Args())
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := engine.New(git.Git{}, version)
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		switch {
		case *confirm:
			n, err := eng.ConfirmDeletions(ctx, abs)
			if err != nil {
				fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
				code = 1
				continue
			}
			fmt.Fprintf(stdout, "%s: %d %s confirmed; the next sync sends %s to the server\n", abs, n, plural(n, "deletion", "deletions"), plural(n, "it", "them"))
		case *revert:
			n, err := eng.RevertDeletions(ctx, abs)
			if err != nil {
				fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
				code = 1
				continue
			}
			fmt.Fprintf(stdout, "%s: %d %s restored\n", abs, n, plural(n, "file", "files"))
		default:
			paths, err := eng.PendingDeletions(ctx, abs)
			if err != nil {
				fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
				code = 1
				continue
			}
			if len(paths) == 0 {
				fmt.Fprintf(stdout, "%s: no pending deletions\n", abs)
				continue
			}
			fmt.Fprintf(stdout, "%s: %d pending %s\n", abs, len(paths), plural(len(paths), "deletion", "deletions"))
			for _, p := range paths {
				fmt.Fprintf(stdout, "  %s\n", p)
			}
		}
	}
	return code
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func printResult(w io.Writer, dir string, r state.Result) {
	line := dir + ": " + r.Status
	if r.Head != "" && len(r.Head) >= 7 {
		line += " (" + r.Head[:7] + ")"
	}
	fmt.Fprintln(w, line)
	for _, m := range r.Messages {
		parts := []string{m.Code}
		if m.Path != "" {
			parts = append(parts, m.Path)
		}
		if m.Detail != "" {
			parts = append(parts, strings.TrimSpace(m.Detail))
		}
		fmt.Fprintln(w, "  "+strings.Join(parts, ": "))
	}
}

func profileDir(profile string) (string, error) {
	base, err := config.BaseDir()
	if err != nil {
		return "", err
	}
	return config.ProfileDir(base, profile)
}

func checkGit(ctx context.Context) error {
	v, err := git.Git{}.Version(ctx)
	if err != nil {
		return fmt.Errorf("git not found or not working: %v", err)
	}
	if !v.AtLeast(git.MinVersion) {
		return fmt.Errorf("git %s is too old, %s or newer required", v, git.MinVersion)
	}
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
