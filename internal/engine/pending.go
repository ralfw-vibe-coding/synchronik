package engine

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"synchronik/internal/fsx"
	"synchronik/internal/git"
	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// States of outgoing changes (synk pending, step 8b).
const (
	PendingWaiting  = "waiting"  // changed locally, waits for the quiet time
	PendingReady    = "ready"    // will be committed and sent with the next pass
	PendingUnpushed = "unpushed" // committed, not yet on the server (e.g. offline)
	PendingHeld     = "held"     // deletion held back (F13), needs "synk deletions"
	PendingBlocked  = "blocked"  // will not be sent: invalid name, too large, …
)

// PendingFile is a local change that has not reached the server yet.
type PendingFile struct {
	Path    string    `json:"path"`
	State   string    `json:"state"`
	ReadyAt time.Time `json:"ready_at,omitzero"` // waiting: when it will be sent
	Reason  string    `json:"reason,omitempty"`  // blocked: message code and detail
}

// Pending lists what has not reached the server yet, without changing anything.
func (e Engine) Pending(ctx context.Context, dir string) ([]PendingFile, error) {
	gitDir, msg, err := e.openRepo(ctx, dir)
	if msg != "" {
		return nil, err
	}
	synkDir := filepath.Join(gitDir, "synk")
	cfg, err := e.localConfig(ctx, dir)
	if err != nil {
		return nil, err
	}
	head, err := e.revParse(ctx, dir, "HEAD")
	if err != nil {
		return nil, err
	}
	var list []PendingFile

	// Not yet committed.
	deferred := map[string]bool{}
	if ds, err := state.LoadDeferred(synkDir); err == nil {
		for _, d := range ds {
			deferred[d.Path] = true
		}
	}
	out, err := e.run(ctx, dir, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var changes []git.StatusEntry
	for _, c := range git.ParseStatusZ(out) {
		if !deferred[c.Path] {
			changes = append(changes, c)
		}
	}
	tracked, err := e.trackedFiles(ctx, dir)
	if err != nil {
		return nil, err
	}
	sel := plan.SelectStageable(changes, tracked, utf16Len(dir))
	for _, p := range sel.Problems {
		list = append(list, PendingFile{Path: p.Path, State: PendingBlocked, Reason: strings.TrimSuffix(p.Code+": "+p.Detail, ": ")})
	}
	settings, _ := e.sharedSettings(ctx, dir, head)
	quiet := plan.QuietTime(cfg.get("synk.quietTime"))
	now := time.Now()
	var deletions []int
	for _, p := range sel.Stage {
		f := PendingFile{Path: p, State: PendingReady}
		if fi, err := os.Lstat(abs(dir, p)); err == nil {
			switch {
			case fi.Mode().IsRegular() && fi.Size() > settings.MaxFileSize:
				f.State = PendingBlocked
				f.Reason = MsgFileTooLarge + ": " + plan.FormatSize(fi.Size()) + " > " + plan.FormatSize(settings.MaxFileSize)
			case !settled(fi, abs(dir, p), now, quiet):
				f.State, f.ReadyAt = PendingWaiting, readyTime(fi, quiet, now)
			}
		} else if at := deletionReadyAt(dir, p, quiet); now.Before(at) {
			f.State, f.ReadyAt = PendingWaiting, at
		} else {
			deletions = append(deletions, len(list))
		}
		list = append(list, f)
	}
	if plan.HoldDeletions(len(deletions), plan.DeleteThreshold(cfg.get("synk.deleteThreshold"))) {
		for _, i := range deletions {
			list[i].State = PendingHeld
		}
	}

	// Committed, not yet on the server.
	if head != "" {
		remote, err := e.revParse(ctx, dir, "refs/remotes/origin/"+cfg.get("synk.branch"))
		if err != nil {
			return nil, err
		}
		var names string
		if remote == "" { // nothing on the server yet
			names, err = e.run(ctx, dir, "ls-tree", "-r", "-z", "--name-only", head)
		} else if ahead, _ := e.isAncestor(ctx, dir, head, remote); !ahead {
			base, berr := e.run(ctx, dir, "merge-base", remote, head)
			if berr != nil {
				return nil, berr
			}
			names, err = e.run(ctx, dir, "diff", "--name-only", "-z", "--no-renames", strings.TrimSpace(base), head)
		}
		if err != nil {
			return nil, err
		}
		for _, p := range strings.Split(names, "\x00") {
			if p != "" {
				list = append(list, PendingFile{Path: p, State: PendingUnpushed})
			}
		}
	}
	if cfg.get("synk.readOnly") == "true" { // F14: nothing here will ever be sent
		for i := range list {
			list[i].State, list[i].ReadyAt, list[i].Reason = PendingBlocked, time.Time{}, MsgReadOnlyLocalChanges
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	return list, nil
}

func readyTime(fi os.FileInfo, quiet time.Duration, now time.Time) time.Time {
	at := fsx.ChangeTime(fi).Add(quiet)
	if at.Before(now) { // quiet, but still being written
		at = now
	}
	return at
}

// Push runs a sync pass in which the given paths (files or folders, relative to dir)
// skip the quiet time; no paths means all local changes (step 8b). Files still being
// written and held-back deletions stay protected.
func (e Engine) Push(ctx context.Context, dir string, paths []string) state.Result {
	set := &pathSet{all: len(paths) == 0}
	for _, p := range paths {
		set.paths = append(set.paths, norm.NFC.String(strings.Trim(filepath.ToSlash(p), "/")))
	}
	e.sendNow = set
	return e.Sync(ctx, dir)
}

// pathSet matches repository paths against files and folders.
type pathSet struct {
	all   bool
	paths []string
}

func (s *pathSet) has(p string) bool {
	if s == nil {
		return false
	}
	if s.all {
		return true
	}
	p = norm.NFC.String(p)
	for _, q := range s.paths {
		if q == "" || q == "." || p == q || strings.HasPrefix(p, q+"/") {
			return true
		}
	}
	return false
}
