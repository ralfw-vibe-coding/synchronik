// Package engine integrates decisions (internal/plan) with operations (internal/git, …).
// It implements "synk add" and the sync pass (architecture section 2).
package engine

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"unicode/utf16"

	"synchronik/internal/git"
)

// Engine runs synk operations.
type Engine struct {
	Git     git.Git
	Version string // synk version, written into commit trailers
	Host    string // short host name, written into commit trailers
	// Exe is the path of the synk executable. If set, git gets the credentials for
	// http(s) remotes from "synk credential" (architecture 7); tests leave it empty.
	Exe string

	sendNow *pathSet // paths that skip the quiet time in this pass (synk push)
}

// New creates an engine with sensible defaults.
func New(g git.Git, version string) Engine {
	return Engine{Git: g, Version: version, Host: shortHost()}
}

func shortHost() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "unknown"
	}
	if i := strings.IndexByte(h, '.'); i > 0 {
		h = h[:i]
	}
	return strings.ToLower(h)
}

func (e Engine) run(ctx context.Context, dir string, args ...string) (string, error) {
	return e.Git.Run(ctx, dir, args...)
}

func (e Engine) runIn(ctx context.Context, dir string, stdin string, args ...string) (string, error) {
	return e.Git.RunInput(ctx, dir, []byte(stdin), args...)
}

// revParse returns the commit id of ref, or "" if it does not exist.
func (e Engine) revParse(ctx context.Context, dir, ref string) (string, error) {
	out, err := e.run(ctx, dir, "rev-parse", "-q", "--verify", ref+"^{commit}")
	if err != nil {
		if git.ExitCode(err) == 1 {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// isAncestor reports whether a is an ancestor of (or equal to) b.
func (e Engine) isAncestor(ctx context.Context, dir, a, b string) (bool, error) {
	_, err := e.run(ctx, dir, "merge-base", "--is-ancestor", a, b)
	if err == nil {
		return true, nil
	}
	if git.ExitCode(err) == 1 {
		return false, nil
	}
	return false, err
}

func (e Engine) configGet(ctx context.Context, dir, key string) string {
	out, err := e.run(ctx, dir, "config", "--get", key)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// repoSettings are applied by "synk add" and re-checked by every sync pass (architecture 6).
func repoSettings() [][2]string {
	s := [][2]string{
		{"core.autocrlf", "false"},
		{"core.precomposeunicode", "true"},
		{"core.longpaths", "true"},
		{"core.quotepath", "false"},
		{"fetch.prune", "true"},
	}
	if runtime.GOOS == "windows" {
		s = append(s, [2]string{"http.sslBackend", "schannel"})
	}
	return s
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

func pathExistsNonEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return len(entries) > 0, nil
}
