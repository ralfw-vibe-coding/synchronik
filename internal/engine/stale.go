package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"synchronik/internal/fsx"
	"synchronik/internal/git"
	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// MsgStaleSaveMerged: a save based on an older version was merged with the newer one
// (text files); the result is committed in the next pass. Path: the file.
const MsgStaleSaveMerged = "stale_save_merged"

// openedBefore reads, before synk replaces files, when each was last opened in an
// application. Git drops that information when it writes a file, so it is kept in the
// arrival record. Files never opened in an application are left out.
func openedBefore(dir string, paths []string) map[string]time.Time {
	res := map[string]time.Time{}
	for _, p := range paths {
		if t, ok := fsx.LastOpened(abs(dir, p)); ok {
			res[p] = t
		}
	}
	return res
}

// recordArrivals notes that synk just wrote new versions of files (architecture 6.3).
// old maps each path to the blob it had before.
func recordArrivals(synkDir string, opened map[string]time.Time, old map[string]string) error {
	if len(opened) == 0 {
		return nil
	}
	now := time.Now()
	arrivals, err := state.LoadArrivals(synkDir, now, plan.ArrivalTTL)
	if err != nil {
		return err
	}
	for p, t := range opened {
		if o := old[p]; o != "" {
			arrivals[p] = state.Arrival{Path: p, Time: now, Old: o, Opened: t}
		}
	}
	return state.SaveArrivals(synkDir, arrivals)
}

// handleStaleSaves finds settled local changes that are saves based on a version older
// than the one synk wrote (a program kept the file in memory, without lock or handle).
// Text files are merged with the newer version; otherwise, or if that does not work, the
// local save becomes a conflicted copy and the newer version is restored. Those paths are
// removed from ready; a merged file is committed in a later pass.
func (e Engine) handleStaleSaves(ctx context.Context, dir, synkDir string, ready []string, stamps map[string]stamp) ([]string, []state.Message, error) {
	arrivals, err := state.LoadArrivals(synkDir, time.Now(), plan.ArrivalTTL)
	if err != nil || len(arrivals) == 0 {
		return ready, nil, err
	}
	var candidates []string
	for _, p := range ready {
		a, ok := arrivals[p]
		st, exists := stamps[p]
		if !ok || !exists {
			continue
		}
		last, known := fsx.LastOpened(abs(dir, p))
		if plan.StaleSave(a.Opened, a.Time, last, known, st.mod) {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		return ready, nil, nil
	}
	head, err := e.treeEntries(ctx, dir, "HEAD", candidates)
	if err != nil {
		return ready, nil, err
	}

	handled := map[string]bool{}
	var msgs []state.Message
	var copies []string
	for _, p := range candidates {
		a := arrivals[p]
		hb, tracked := head[p]
		if !tracked {
			continue
		}
		cur, err := e.hashFile(ctx, dir, p)
		if err != nil {
			return ready, msgs, err
		}
		if cur == hb.OID || (a.Resolved != "" && cur == a.Resolved) {
			continue // unchanged, or synk's own merge result
		}
		if plan.IsTextPath(p) {
			merged, clean, err := e.mergeText(ctx, dir, synkDir, p, a.Old, hb.OID)
			if err != nil {
				return ready, msgs, err
			}
			if clean {
				if err := os.WriteFile(abs(dir, p), merged, 0o644); err != nil {
					return ready, msgs, err
				}
				if a.Resolved, err = e.hashFile(ctx, dir, p); err != nil {
					return ready, msgs, err
				}
				arrivals[p] = a
				handled[p] = true
				msgs = append(msgs, state.Message{Code: MsgStaleSaveMerged, Path: p})
				continue
			}
		}
		name, err := e.keepAsConflictCopy(ctx, dir, p)
		if err != nil {
			return ready, msgs, err
		}
		handled[p] = true
		copies = append(copies, name) // the settled save itself: commit it in this pass
		msgs = append(msgs, state.Message{Code: MsgConflictCopyCreated, Path: p, Detail: name})
	}
	if err := state.SaveArrivals(synkDir, arrivals); err != nil {
		return ready, msgs, err
	}
	kept := ready[:0]
	for _, p := range ready {
		if !handled[p] {
			kept = append(kept, p)
		}
	}
	return append(kept, copies...), msgs, nil
}

func (e Engine) hashFile(ctx context.Context, dir, p string) (string, error) {
	out, err := e.run(ctx, dir, "--literal-pathspecs", "hash-object", "--", p)
	return strings.TrimSpace(out), err
}

// mergeText merges the local file p (based on blob base) with blob theirs.
func (e Engine) mergeText(ctx context.Context, dir, synkDir, p, base, theirs string) ([]byte, bool, error) {
	tmp, err := os.MkdirTemp(synkDir, "merge-")
	if err != nil {
		return nil, false, err
	}
	defer os.RemoveAll(tmp)
	write := func(name, blob string) (string, error) {
		out, err := e.run(ctx, dir, "cat-file", "blob", blob)
		if err != nil {
			return "", err
		}
		f := filepath.Join(tmp, name)
		return f, os.WriteFile(f, []byte(out), 0o644)
	}
	baseFile, err := write("base", base)
	if err != nil {
		return nil, false, err
	}
	theirsFile, err := write("theirs", theirs)
	if err != nil {
		return nil, false, err
	}
	out, err := e.run(ctx, dir, "merge-file", "-p", "-q", abs(dir, p), baseFile, theirsFile)
	if err != nil {
		if code := git.ExitCode(err); code > 0 && code < 128 {
			return nil, false, nil // conflicts
		}
		return nil, false, err
	}
	return []byte(out), true, nil
}

// keepAsConflictCopy renames the local file to a conflicted copy (time: its modification
// time, user: the local author) and restores the committed version under the name.
func (e Engine) keepAsConflictCopy(ctx context.Context, dir, p string) (string, error) {
	fi, err := os.Lstat(abs(dir, p))
	if err != nil {
		return "", err
	}
	tracked, err := e.trackedFiles(ctx, dir)
	if err != nil {
		return "", err
	}
	taken := takenNames(tracked)
	user := e.configGet(ctx, dir, "user.name")
	when := fi.ModTime().Local()
	name := plan.ConflictCopyName(p, when, user, 1)
	for n := 2; taken.has(name) || fileExists(abs(dir, name)); n++ {
		name = plan.ConflictCopyName(p, when, user, n)
	}
	if err := os.Rename(abs(dir, p), abs(dir, name)); err != nil {
		return "", err
	}
	_, err = e.run(ctx, dir, "--literal-pathspecs", "checkout", "-q", "HEAD", "--", p)
	return name, err
}
