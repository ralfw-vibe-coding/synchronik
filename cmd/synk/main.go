// Command synk is the sync engine of Synchronik.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"synchronik/internal/git"
)

// version is set at build time via -ldflags "-X main.version=…".
var version = "dev"

const usage = `synk – Synchronik sync engine

Usage:
  synk [--profile <name>] <command> [arguments]

Commands:
  version     Show synk and git versions and check requirements
  help        Show this help

Environment:
  SYNK_PROFILE   Profile to use (default "default")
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
	_ = profile // used by upcoming commands

	if fs.NArg() == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch cmd := fs.Arg(0); cmd {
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

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
