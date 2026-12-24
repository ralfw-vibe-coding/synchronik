package engine

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"synchronik/internal/state"
)

// ErrBusy means another sync pass holds the lock of the repository.
var ErrBusy = errors.New("another synk process is working on this folder; try again shortly")

// PendingDeletions lists files that are in the last commit but missing in the folder.
// After a sync pass these are exactly the held-back deletions (F13).
func (e Engine) PendingDeletions(ctx context.Context, dir string) ([]string, error) {
	if _, msg, err := e.openRepo(ctx, dir); msg != "" {
		return nil, fmt.Errorf("%s: %v", msg, err)
	}
	out, err := e.run(ctx, dir, "ls-files", "-z", "--deleted")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// ConfirmDeletions commits all pending deletions, regardless of the threshold.
// The next sync pass pushes them. It returns the number of committed deletions.
func (e Engine) ConfirmDeletions(ctx context.Context, dir string) (int, error) {
	var n int
	err := e.withLock(ctx, dir, func() error {
		paths, err := e.PendingDeletions(ctx, dir)
		if err != nil || len(paths) == 0 {
			return err
		}
		n = len(paths)
		return e.commitDeletions(ctx, dir, paths)
	})
	return n, err
}

// RevertDeletions restores all pending deletions from the last commit. Only files that
// are missing are restored, so no unsaved content can be overwritten (I2).
func (e Engine) RevertDeletions(ctx context.Context, dir string) (int, error) {
	var n int
	err := e.withLock(ctx, dir, func() error {
		paths, err := e.PendingDeletions(ctx, dir)
		if err != nil || len(paths) == 0 {
			return err
		}
		n = len(paths)
		stdin := strings.Join(paths, "\x00") + "\x00"
		_, err = e.runIn(ctx, dir, stdin, "--literal-pathspecs", "checkout", "-q", "HEAD", "--pathspec-from-file=-", "--pathspec-file-nul")
		return err
	})
	return n, err
}

// withLock runs fn while holding the repository lock (L6).
func (e Engine) withLock(ctx context.Context, dir string, fn func() error) error {
	gitDir, msg, err := e.openRepo(ctx, dir)
	if msg != "" {
		return fmt.Errorf("%s: %v", msg, err)
	}
	if op := foreignOperation(gitDir); op != "" {
		return fmt.Errorf("another git operation is in progress (%s)", op)
	}
	lock, err := state.Acquire(filepath.Join(gitDir, "synk"))
	if errors.Is(err, state.ErrLocked) {
		return ErrBusy
	}
	if err != nil {
		return err
	}
	defer lock.Release()
	return fn()
}
