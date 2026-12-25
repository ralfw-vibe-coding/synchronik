package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"synchronik/internal/plan"
)

// MsgGitLFSMissing: Git LFS is not installed or cannot be set up for the folder.
// Without it, binary files would arrive as small pointer files, so synk stops.
const MsgGitLFSMissing = "git_lfs_missing"

// errLFS marks errors from setting up Git LFS.
var errLFS = errors.New("git lfs unavailable")

// lfsSettings keep only the current version of LFS files locally (N2):
// git lfs prune keeps what HEAD needs and what is not yet pushed, nothing older.
// Lock verification stays off until file locks are supported (F22).
func lfsSettings() [][2]string {
	return [][2]string{
		{"lfs.fetchrecentrefsdays", "0"},
		{"lfs.fetchrecentcommitsdays", "0"},
		{"lfs.pruneoffsetdays", "0"},
		{"lfs.locksverify", "false"},
	}
}

// ensureLFS installs the LFS filters and the pre-push hook for the repository, unless they
// are there. The hook uploads LFS objects on every push, also for other git tools in the
// folder (F28). The other LFS hooks only serve file locks (F22, not used yet) and cost a
// process start on every commit and checkout; synk removes them.
// cfg is the repository's configuration (see localConfig).
func (e Engine) ensureLFS(ctx context.Context, dir string, cfg gitConfig) error {
	out, err := e.run(ctx, dir, "rev-parse", "--path-format=absolute", "--git-path", "hooks")
	if err != nil {
		return err
	}
	hooks := strings.TrimSpace(out)
	if cfg.get("filter.lfs.process") == "" || !isLFSHook(hooks, "pre-push") {
		if _, err := e.run(ctx, dir, "lfs", "install", "--local"); err != nil {
			return fmt.Errorf("%w: %v", errLFS, err)
		}
		if !isLFSHook(hooks, "pre-push") {
			return fmt.Errorf("%w: the pre-push hook does not upload LFS files", errLFS)
		}
	}
	for _, h := range []string{"post-checkout", "post-commit", "post-merge"} {
		if isLFSHook(hooks, h) {
			if err := os.Remove(filepath.Join(hooks, h)); err != nil {
				return err
			}
		}
	}
	return nil
}

// isLFSHook reports whether a hook exists and is the one Git LFS writes ("git lfs <name>").
func isLFSHook(hooks, name string) bool {
	b, err := os.ReadFile(filepath.Join(hooks, name))
	return err == nil && strings.Contains(string(b), "git lfs "+name)
}

// gitConfig is the configuration of a repository as read by localConfig.
type gitConfig map[string]string

// get returns the value of key. Git reports section and variable names in lower case
// ("synk.quiettime"), so keys are looked up case-insensitively.
func (c gitConfig) get(key string) string { return c[strings.ToLower(key)] }

// localConfig reads the configuration that applies in the repository in one git call.
// For keys set more than once, the last value wins, as in git.
func (e Engine) localConfig(ctx context.Context, dir string) (gitConfig, error) {
	out, err := e.run(ctx, dir, "config", "--list", "-z")
	if err != nil {
		return nil, err
	}
	cfg := gitConfig{}
	for _, entry := range strings.Split(out, "\x00") {
		if entry == "" {
			continue
		}
		k, v, _ := strings.Cut(entry, "\n")
		cfg[strings.ToLower(k)] = v
	}
	return cfg, nil
}

// writeAttributes adds or updates the managed LFS block in .gitattributes (architecture 6.1).
// The changed file is committed by the next sync pass like any other change.
func writeAttributes(dir string) error {
	p := filepath.Join(dir, ".gitattributes")
	old, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	updated := plan.UpsertManagedBlock(string(old), plan.AttributesBlock())
	if updated == string(old) {
		return nil
	}
	return os.WriteFile(p, []byte(updated), 0o644)
}

// pruneLFS removes LFS versions that are neither checked out nor unpushed, at most once
// per synk.lfsPruneInterval. Failures only delay the cleanup; nothing depends on it.
func (e Engine) pruneLFS(ctx context.Context, dir, synkDir string) {
	interval := plan.LFSPruneInterval(e.configGet(ctx, dir, "synk.lfsPruneInterval"))
	if fi, err := os.Stat(filepath.Join(synkDir, "lfs-pruned")); err == nil && time.Since(fi.ModTime()) < interval {
		return
	}
	if _, err := e.run(ctx, dir, "lfs", "prune"); err != nil {
		return
	}
	markPruned(synkDir)
}

// markPruned records that old LFS versions were removed now. A fresh clone has none.
func markPruned(synkDir string) {
	_ = os.MkdirAll(synkDir, 0o755)
	_ = os.WriteFile(filepath.Join(synkDir, "lfs-pruned"), []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)
}
