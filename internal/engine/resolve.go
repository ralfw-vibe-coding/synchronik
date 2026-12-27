package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// What the user keeps when resolving a conflict.
const (
	KeepAccepted = "accepted" // the version with the name; the other one goes
	KeepOther    = "other"    // the other version replaces the accepted one (or: the deletion happens)
	KeepBoth     = "both"     // both stay; the copy gets a normal name ("version" instead of "conflict")
)

// ErrChangedMeanwhile means a version of the conflict was changed after the last pass:
// deciding now could throw away unsent work (I2).
var ErrChangedMeanwhile = errors.New("a version was changed since the last sync; wait until it is synced and decide again")

// ResolveConflict carries out the user's decision for the next conflict of file p (the
// one ConflictList shows) and commits it; the next pass sends it. The version that goes
// stays in the history.
func (e Engine) ResolveConflict(ctx context.Context, dir, p, keep string) error {
	return e.withLock(ctx, dir, func() error {
		list, err := e.ConflictList(ctx, dir)
		if err != nil {
			return err
		}
		var c *Conflict
		for i := range list {
			if list[i].Path == p {
				c = &list[i]
			}
		}
		if c == nil {
			return fmt.Errorf("no open conflict for %s", p)
		}
		if c.Kind == ConflictDeleted {
			return e.resolveDeleted(ctx, dir, *c, keep)
		}
		return e.resolveVersions(ctx, dir, *c, keep)
	})
}

func (e Engine) resolveVersions(ctx context.Context, dir string, c Conflict, keep string) error {
	orig, copyPath := c.Path, c.Other.Path
	switch keep {
	case KeepAccepted:
		if err := e.unchanged(ctx, dir, copyPath); err != nil {
			return err
		}
		if _, err := e.run(ctx, dir, "--literal-pathspecs", "rm", "-q", "--", copyPath); err != nil {
			return err
		}
		return e.commitPaths(ctx, dir, "synk: conflict resolved", copyPath)
	case KeepOther:
		if c.Accepted.Folder {
			return fmt.Errorf("%s is a folder; keep both or delete the copy", orig)
		}
		if err := e.unchanged(ctx, dir, orig, copyPath); err != nil {
			return err
		}
		if _, err := e.run(ctx, dir, "--literal-pathspecs", "mv", "-f", "--", copyPath, orig); err != nil {
			return err
		}
		return e.commitPaths(ctx, dir, "synk: conflict resolved", copyPath, orig)
	case KeepBoth:
		if err := e.unchanged(ctx, dir, copyPath); err != nil {
			return err
		}
		name := plan.KeptVersionName(copyPath)
		if _, err := os.Lstat(abs(dir, name)); err == nil {
			return fmt.Errorf("%s already exists", name)
		}
		if _, err := e.run(ctx, dir, "--literal-pathspecs", "mv", "--", copyPath, name); err != nil {
			return err
		}
		return e.commitPaths(ctx, dir, "synk: conflict resolved", copyPath, name)
	}
	return fmt.Errorf("unknown choice %q", keep)
}

func (e Engine) resolveDeleted(ctx context.Context, dir string, c Conflict, keep string) error {
	gitDir, _, err := e.openRepo(ctx, dir)
	if err != nil {
		return err
	}
	synkDir := filepath.Join(gitDir, "synk")
	switch keep {
	case KeepAccepted: // the file stays
	case KeepOther: // the deletion happens after all
		if err := e.unchanged(ctx, dir, c.Path); err != nil {
			return err
		}
		if _, err := e.run(ctx, dir, "--literal-pathspecs", "rm", "-q", "--", c.Path); err != nil {
			return err
		}
		msg := plan.CommitMessage("synk: 1 deleted", plan.KindDeletions, e.Host, e.Version)
		if _, err := e.runIn(ctx, dir, msg, "--literal-pathspecs", "commit", "-q", "--no-verify", "-F", "-", "--", c.Path); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown choice %q", keep)
	}
	list, err := state.LoadKept(synkDir)
	if err != nil {
		return err
	}
	var rest []state.Kept
	for _, k := range list {
		if k.Path != c.Path {
			rest = append(rest, k)
		}
	}
	return state.SaveKept(synkDir, rest)
}

// unchanged makes sure the files are exactly as in the last commit.
func (e Engine) unchanged(ctx context.Context, dir string, paths ...string) error {
	args := append([]string{"--literal-pathspecs", "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--"}, paths...)
	out, err := e.run(ctx, dir, args...)
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "" {
		return ErrChangedMeanwhile
	}
	gitDir, _, err := e.openRepo(ctx, dir)
	if err != nil {
		return err
	}
	deferred, err := state.LoadDeferred(filepath.Join(gitDir, "synk"))
	if err != nil {
		return err
	}
	for _, d := range deferred {
		for _, p := range paths {
			if d.Path == p {
				return ErrChangedMeanwhile
			}
		}
	}
	return nil
}

// commitPaths commits only the given paths (staged by git rm/mv) as one change.
func (e Engine) commitPaths(ctx context.Context, dir, subject string, paths ...string) error {
	msg := plan.CommitMessage(subject, plan.KindChanges, e.Host, e.Version)
	args := append([]string{"--literal-pathspecs", "commit", "-q", "--no-verify", "-F", "-", "--"}, paths...)
	_, err := e.runIn(ctx, dir, msg, args...)
	return err
}
