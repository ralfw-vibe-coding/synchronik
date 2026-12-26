package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"synchronik/internal/git"
	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// Pause stops synchronizing the folder until Resume (git config synk.paused).
func (e Engine) Pause(ctx context.Context, dir string) error {
	if _, msg, err := e.openRepo(ctx, dir); msg != "" {
		return err
	}
	_, err := e.run(ctx, dir, "config", "synk.paused", "true")
	return err
}

// Resume continues synchronizing the folder.
func (e Engine) Resume(ctx context.Context, dir string) error {
	if _, msg, err := e.openRepo(ctx, dir); msg != "" {
		return err
	}
	_, err := e.run(ctx, dir, "config", "--unset", "synk.paused")
	if git.ExitCode(err) == 5 { // was not paused
		return nil
	}
	return err
}

// Status returns the result of the last pass without running one (F16). A pause set
// since then is shown right away. A folder that never had a pass has status "unknown".
func (e Engine) Status(ctx context.Context, dir string) state.Result {
	r := state.Result{Repo: dir, Status: state.Unknown}
	gitDir, msg, err := e.openRepo(ctx, dir)
	if msg != "" {
		return fail(r, state.Error, msg, "", err)
	}
	if last, err := state.Load(filepath.Join(gitDir, "synk")); err == nil {
		r = last
		r.Repo = dir
	} else if !errors.Is(err, os.ErrNotExist) {
		return fail(r, state.Error, MsgGitError, "", err)
	}
	r.ReadOnly = e.configGet(ctx, dir, "synk.readOnly") == "true"
	if e.configGet(ctx, dir, "synk.paused") == "true" && r.Status != state.Paused {
		r.Status = state.Paused
		r.Messages = []state.Message{{Code: MsgPausedByUser}}
	}
	return r
}

// Interval is how often "synk watch" runs a pass for the folder (synk.interval, F7).
func (e Engine) Interval(ctx context.Context, dir string) time.Duration {
	return plan.SyncInterval(e.configGet(ctx, dir, "synk.interval"))
}

// ReadyAt returns when local changes reported by a pass may be committed (zero if none wait).
func ReadyAt(r state.Result) time.Time {
	for _, m := range r.Messages {
		if m.Code == MsgWaitingForQuiet {
			if t, err := time.Parse(time.RFC3339, m.Params["until"]); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

// LogPath returns the path of the folder's log file.
func (e Engine) LogPath(ctx context.Context, dir string) (string, error) {
	gitDir, msg, err := e.openRepo(ctx, dir)
	if msg != "" {
		return "", err
	}
	return filepath.Join(strings.TrimSpace(gitDir), "synk", state.LogName), nil
}
