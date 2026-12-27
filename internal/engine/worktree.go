package engine

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"synchronik/internal/fsx"
	"synchronik/internal/git"
	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// Message codes of step 6 (stable, part of the status interface).
const (
	MsgUpdateDeferred   = "update_deferred"             // path: incoming change waits until the file is closed
	MsgUpdateMerged     = "update_merged"               // path: local and incoming change of a text file were merged
	MsgWaitingForQuiet  = "waiting_for_quiet_time"      // detail: number of local changes not yet committed
	MsgOpenCheckFailed  = "open_file_check_unavailable" // detail: why; only lock files were checked
	zeroOID             = "0000000000000000000000000000000000000000"
	updateIndexFileName = "update-index"
)

func (e Engine) quietTime(ctx context.Context, dir string) time.Duration {
	return plan.QuietTime(e.configGet(ctx, dir, "synk.quietTime"))
}

func abs(dir, rel string) string { return filepath.Join(dir, filepath.FromSlash(rel)) }

// openSet reports which of the given files another program has open: a lock file next
// to it (Office, LibreOffice) or an open handle (lsof / Restart Manager), architecture 6.3.
// If the handle check fails, the result rests on lock files only and a message says so.
func (e Engine) openSet(ctx context.Context, dir string, paths []string) (map[string]bool, []state.Message) {
	open := map[string]bool{}
	siblings := map[string][]string{}
	var existing []string
	for _, p := range paths {
		d := path.Dir(p)
		if _, ok := siblings[d]; !ok {
			entries, _ := os.ReadDir(abs(dir, d))
			for _, en := range entries {
				siblings[d] = append(siblings[d], en.Name())
			}
		}
		if plan.OpenByLockFile(p, siblings[d]) {
			open[p] = true
			continue
		}
		if _, err := os.Lstat(abs(dir, p)); err == nil {
			existing = append(existing, abs(dir, p))
		}
	}
	handles, err := fsx.OpenFiles(ctx, existing)
	for _, p := range paths {
		if plan.HeldOpen(handles[abs(dir, p)]) {
			open[p] = true
		}
	}
	if err != nil {
		return open, []state.Message{{Code: MsgOpenCheckFailed, Detail: err.Error()}}
	}
	return open, nil
}

// settled reports whether a local file may be touched or committed: unchanged for the
// quiet time and not being written right now (A8).
func settled(fi os.FileInfo, absPath string, now time.Time, quiet time.Duration) bool {
	if !plan.IsQuiet(fsx.ChangeTime(fi), now, quiet) {
		return false
	}
	return !fi.Mode().IsRegular() || !fsx.BeingWritten(absPath)
}

// deletionSettled uses the change time of the nearest existing folder: deleting or
// renaming a file changes its folder. This keeps the temporary disappearance of a file
// during "safe save" (write new, delete old, rename) from being committed.
func deletionSettled(dir, rel string, now time.Time, quiet time.Duration) bool {
	return !now.Before(deletionReadyAt(dir, rel, quiet))
}

// deletionReadyAt is when a deletion may be committed (see deletionSettled).
func deletionReadyAt(dir, rel string, quiet time.Duration) time.Time {
	for d := path.Dir(rel); ; d = path.Dir(d) {
		if fi, err := os.Stat(abs(dir, d)); err == nil {
			return fsx.ChangeTime(fi).Add(quiet)
		}
		if d == "." || d == "/" {
			return time.Time{}
		}
	}
}

type stamp struct {
	size int64
	mod  time.Time
}

// rawChange is one line of "git diff-tree -r -z --no-renames <a> <b>".
type rawChange struct {
	oldMode, newMode, oldOID, newOID string
	status                           byte
	path                             string
}

func parseRawZ(out string) []rawChange {
	f := strings.Split(out, "\x00")
	var res []rawChange
	for i := 0; i+1 < len(f); i += 2 {
		meta := strings.Fields(strings.TrimPrefix(f[i], ":"))
		if len(meta) != 5 {
			continue
		}
		res = append(res, rawChange{meta[0], meta[1], meta[2], meta[3], meta[4][0], f[i+1]})
	}
	return res
}

// updateWorkTree moves HEAD to target (a descendant of HEAD) and updates the folder.
// Files that are open or changed locally are left untouched (deferred, architecture 6.3):
// HEAD and the index get the new version, marked skip-worktree, and the old content is
// recorded in deferred.json. processDeferred finishes them later.
func (e Engine) updateWorkTree(ctx context.Context, dir, synkDir, target string) ([]state.Message, error) {
	head, err := e.revParse(ctx, dir, "HEAD")
	if err != nil {
		return nil, err
	}
	if head == "" {
		_, err := e.run(ctx, dir, "merge", "-q", "--ff-only", target)
		return nil, err
	}
	if head == target {
		return nil, nil
	}
	out, err := e.run(ctx, dir, "diff-tree", "-r", "-z", "--no-renames", head, target)
	if err != nil {
		return nil, err
	}
	changes := parseRawZ(out)

	list, err := state.LoadDeferred(synkDir)
	if err != nil {
		return nil, err
	}
	deferred := map[string]bool{}
	for _, d := range list {
		deferred[d.Path] = true
	}

	stOut, err := e.run(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	dirty := map[string]bool{}
	for _, s := range git.ParseStatusZ(stOut) {
		dirty[s.Path] = true
		if s.OrigPath != "" {
			dirty[s.OrigPath] = true
		}
	}

	newDefer := map[string]string{}
	var candidates []string
	for _, c := range changes {
		if deferred[c.path] {
			continue
		}
		old := c.oldOID
		if old == zeroOID {
			old = ""
		}
		if dirty[c.path] {
			newDefer[c.path] = old
			continue
		}
		if old != "" {
			candidates = append(candidates, c.path)
		}
	}
	openFiles, checkMsgs := e.openSet(ctx, dir, candidates)
	for p := range openFiles {
		for _, c := range changes {
			if c.path == p {
				newDefer[p] = c.oldOID
			}
		}
	}

	// Files synk is about to replace: remember when they were last opened (stale saves).
	oldBlobs := map[string]string{}
	var replaced []string
	for _, c := range changes {
		_, isDeferred := newDefer[c.path]
		if deferred[c.path] || isDeferred || c.oldOID == zeroOID || c.newOID == zeroOID {
			continue
		}
		oldBlobs[c.path] = c.oldOID
		replaced = append(replaced, c.path)
	}
	opened := openedBefore(dir, replaced)

	if len(newDefer) == 0 && len(list) == 0 {
		if _, err := e.run(ctx, dir, "merge", "-q", "--ff-only", target); err != nil {
			return checkMsgs, err
		}
		return checkMsgs, recordArrivals(synkDir, opened, oldBlobs)
	}

	keep := map[string]bool{}
	for p := range deferred {
		keep[p] = true
	}
	for p := range newDefer {
		keep[p] = true
	}
	paths := sortedKeys(keep)

	// Update the folder to an intermediate tree in which the deferred files keep their
	// current version, so git does not touch them.
	inter, err := e.treeWith(ctx, dir, synkDir, target, head, paths)
	if err != nil {
		return nil, err
	}
	if _, err := e.run(ctx, dir, "read-tree", "-m", "-u", head, inter); err != nil {
		return nil, err
	}
	// Index and HEAD get the real new version; the deferred files are marked skip-worktree
	// so they do not count as local changes.
	targetEntries, err := e.treeEntries(ctx, dir, target, paths)
	if err != nil {
		return nil, err
	}
	var place []plan.Placement
	var remove, skip []string
	for _, p := range paths {
		if b, ok := targetEntries[p]; ok {
			place = append(place, plan.Placement{Path: p, Blob: b})
			skip = append(skip, p)
		} else {
			remove = append(remove, p)
		}
	}
	if err := e.addToIndex(ctx, dir, place); err != nil {
		return nil, err
	}
	if err := e.removeFromIndex(ctx, dir, remove); err != nil {
		return nil, err
	}
	if len(skip) > 0 {
		if _, err := e.runIn(ctx, dir, strings.Join(skip, "\x00")+"\x00", "update-index", "-z", "--skip-worktree", "--stdin"); err != nil {
			return nil, err
		}
	}
	if _, err := e.run(ctx, dir, "update-ref", "-m", "synk: update", "HEAD", target, head); err != nil {
		return nil, err
	}

	msgs := checkMsgs
	for _, p := range sortedKeys(newDefer) {
		list = append(list, state.Deferred{Path: p, Old: newDefer[p]})
		msgs = append(msgs, state.Message{Code: MsgUpdateDeferred, Path: p})
	}
	if err := recordArrivals(synkDir, opened, oldBlobs); err != nil {
		return msgs, err
	}
	return msgs, state.SaveDeferred(synkDir, list)
}

// treeWith returns the tree of commit target in which paths have their entries from
// commit from (or are absent if from has none).
func (e Engine) treeWith(ctx context.Context, dir, synkDir, target, from string, paths []string) (string, error) {
	idx := filepath.Join(synkDir, updateIndexFileName)
	_ = os.Remove(idx)
	defer os.Remove(idx)
	g := e.Git
	g.Env = append(append([]string{}, g.Env...), "GIT_INDEX_FILE="+idx)
	ix := Engine{Git: g, Version: e.Version, Host: e.Host}

	if _, err := ix.run(ctx, dir, "read-tree", target); err != nil {
		return "", err
	}
	fromEntries, err := e.treeEntries(ctx, dir, from, paths)
	if err != nil {
		return "", err
	}
	var place []plan.Placement
	var remove []string
	for _, p := range paths {
		if b, ok := fromEntries[p]; ok {
			place = append(place, plan.Placement{Path: p, Blob: b})
		} else {
			remove = append(remove, p)
		}
	}
	if err := ix.removeFromIndex(ctx, dir, remove); err != nil {
		return "", err
	}
	if err := ix.addToIndex(ctx, dir, place); err != nil {
		return "", err
	}
	out, err := ix.run(ctx, dir, "write-tree")
	return strings.TrimSpace(out), err
}

// treeEntries returns mode and blob of the given files in commit.
func (e Engine) treeEntries(ctx context.Context, dir, commit string, paths []string) (map[string]plan.Blob, error) {
	res := map[string]plan.Blob{}
	if len(paths) == 0 {
		return res, nil
	}
	args := append([]string{"--literal-pathspecs", "ls-tree", "-z", "--full-tree", commit, "--"}, paths...)
	out, err := e.run(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	for _, f := range strings.Split(out, "\x00") {
		meta, p, ok := strings.Cut(f, "\t")
		parts := strings.Fields(meta)
		if ok && len(parts) == 3 && parts[1] == "blob" {
			res[p] = plan.Blob{Mode: parts[0], OID: parts[2]}
		}
	}
	return res, nil
}

// processDeferred finishes deferred updates whose files are closed and settled
// (architecture 6.3). It returns messages and the paths that stay deferred.
func (e Engine) processDeferred(ctx context.Context, dir, synkDir string) ([]state.Message, map[string]bool, error) {
	list, err := state.LoadDeferred(synkDir)
	if err != nil || len(list) == 0 {
		return nil, nil, err
	}
	var paths []string
	for _, d := range list {
		paths = append(paths, d.Path)
	}
	open, msgs := e.openSet(ctx, dir, paths)
	quiet := e.quietTime(ctx, dir)
	now := time.Now()

	var keep []state.Deferred
	still := map[string]bool{}
	for _, d := range list {
		fi, statErr := os.Lstat(abs(dir, d.Path))
		exists := statErr == nil
		if open[d.Path] || (exists && !settled(fi, abs(dir, d.Path), now, quiet)) {
			keep = append(keep, d)
			still[d.Path] = true
			msgs = append(msgs, state.Message{Code: MsgUpdateDeferred, Path: d.Path})
			continue
		}
		opened := openedBefore(dir, []string{d.Path})
		m, wrote, err := e.finishDeferred(ctx, dir, synkDir, d, fi, exists)
		if err != nil {
			return msgs, still, err
		}
		msgs = append(msgs, m...)
		if err := e.recordDeferredKept(ctx, dir, synkDir, m); err != nil {
			return msgs, still, err
		}
		if wrote && d.Old != "" {
			if err := recordArrivals(synkDir, opened, map[string]string{d.Path: d.Old}); err != nil {
				return msgs, still, err
			}
		}
	}
	return msgs, still, state.SaveDeferred(synkDir, keep)
}

// finishDeferred writes the new version of a deferred file. If the file was saved
// locally in the meantime, the local version becomes a conflicted copy, because the
// server version was there first (architecture 6.4).
func (e Engine) finishDeferred(ctx context.Context, dir, synkDir string, d state.Deferred, fi os.FileInfo, exists bool) (msgs []state.Message, wrote bool, err error) {
	entries, err := e.indexEntries(ctx, dir, d.Path)
	if err != nil {
		return nil, false, err
	}
	idx, inIndex := entries[d.Path]
	cur := ""
	if exists {
		out, err := e.run(ctx, dir, "--literal-pathspecs", "hash-object", "--", d.Path)
		if err != nil {
			return nil, false, err
		}
		cur = strings.TrimSpace(out)
	}
	if inIndex {
		if _, err := e.run(ctx, dir, "--literal-pathspecs", "update-index", "--no-skip-worktree", "--", d.Path); err != nil {
			return nil, false, err
		}
	}
	checkout := func() error {
		_, err := e.run(ctx, dir, "--literal-pathspecs", "checkout", "-q", "--", d.Path)
		return err
	}

	switch {
	case cur == d.Old: // unchanged locally: write the new version (the old one is in the history)
		if inIndex {
			return nil, true, checkout()
		}
		if exists {
			return nil, false, os.Remove(abs(dir, d.Path))
		}
		return nil, false, nil
	case cur == "": // deleted locally, changed on the server: the change wins
		if inIndex {
			return []state.Message{{Code: MsgModifiedFileKept, Path: d.Path}}, true, checkout()
		}
		return nil, false, nil
	case inIndex && cur == idx.OID: // same content as the server
		return nil, false, nil
	case !inIndex: // deleted on the server, changed locally: the change wins, it is committed again
		return []state.Message{{Code: MsgModifiedFileKept, Path: d.Path}}, false, nil
	}

	// Changed locally and on the server. Text files are merged first (base = the version
	// both started from); changes in different places need no copy. The merged file is a
	// local change and is committed like any other after the quiet time.
	if inIndex && d.Old != "" && plan.IsTextPath(d.Path) {
		merged, clean, err := e.mergeText(ctx, dir, synkDir, d.Path, d.Old, idx.OID)
		if err != nil {
			return nil, false, err
		}
		if clean {
			if err := os.WriteFile(abs(dir, d.Path), merged, fi.Mode().Perm()); err != nil {
				return nil, false, err
			}
			return []state.Message{{Code: MsgUpdateMerged, Path: d.Path}}, false, nil
		}
	}
	// Overlapping changes or a binary file: keep the local version as a conflicted copy.
	name, err := e.keepAsConflictCopy(ctx, dir, d.Path)
	if err != nil {
		return nil, false, fmt.Errorf("keeping local version of %s: %w", d.Path, err)
	}
	return []state.Message{e.copyCreated(ctx, dir, d.Path, name, plan.CauseEditedWhileDeferred, "HEAD")}, true, nil
}

func (e Engine) indexEntries(ctx context.Context, dir, p string) (map[string]plan.Blob, error) {
	out, err := e.run(ctx, dir, "--literal-pathspecs", "ls-files", "-s", "-z", "--", p)
	if err != nil {
		return nil, err
	}
	res := map[string]plan.Blob{}
	for _, f := range strings.Split(out, "\x00") {
		meta, path, ok := strings.Cut(f, "\t")
		parts := strings.Fields(meta)
		if ok && len(parts) == 3 {
			res[path] = plan.Blob{Mode: parts[0], OID: parts[1]}
		}
	}
	return res, nil
}

func fileExists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// recordDeferredKept remembers who deleted a file that a finished deferred update kept
// (modify beats delete), so the user can still decide for the deletion.
func (e Engine) recordDeferredKept(ctx context.Context, dir, synkDir string, msgs []state.Message) error {
	var kept []state.Kept
	for _, m := range msgs {
		if m.Code != MsgModifiedFileKept {
			continue
		}
		k := state.Kept{Path: m.Path, By: e.configGet(ctx, dir, "user.name"), At: time.Now()} // deleted here
		if out, _ := e.run(ctx, dir, "--literal-pathspecs", "ls-tree", "--name-only", "HEAD", "--", m.Path); strings.TrimSpace(out) == "" {
			at, by, err := e.versionInfo(ctx, dir, "HEAD", m.Path) // deleted on the server
			if err != nil {
				return err
			}
			k.By, k.At = by, at
		}
		kept = append(kept, k)
	}
	return state.AddKept(synkDir, kept...)
}
