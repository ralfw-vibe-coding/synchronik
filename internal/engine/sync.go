package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"synchronik/internal/fsx"
	"synchronik/internal/git"
	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// Message codes produced by the sync pass (stable, part of the status interface).
const (
	MsgLocked            = "locked"
	MsgForeignOperation  = "foreign_git_operation"
	MsgNotOnSyncBranch   = "not_on_sync_branch"
	MsgPausedByUser      = "paused_by_user"
	MsgServerUnreachable = "server_unreachable"
	MsgHistoryRewritten  = "history_rewritten"
	MsgUpdateBlocked     = "update_blocked"
	MsgPushRejected      = "push_rejected"
	MsgGitError          = "git_error"
	MsgFolderMissing     = "folder_missing"    // the synchronized folder is gone (I5)
	MsgNotASynkFolder    = "not_a_synk_folder" // the folder is not the top of its own git repository
	MsgDeletionsHeld     = "deletions_held"    // detail: number of held-back deletions (F13)
)

const maxPushAttempts = 3

// Sync runs one sync pass for the repository in dir (architecture section 2).
// It never force-pushes, never overwrites uncommitted local changes and stops
// when in doubt (invariants I1–I7).
func (e Engine) Sync(ctx context.Context, dir string) state.Result {
	r := state.Result{Repo: dir, Time: time.Now()}

	gitDir, msg, err := e.openRepo(ctx, dir)
	if msg != "" {
		r.Status = state.Paused
		if msg == MsgNotASynkFolder {
			r.Status = state.Error
		}
		return fail(r, r.Status, msg, "", err) // no .git/synk to write the status to
	}
	synkDir := filepath.Join(gitDir, "synk")

	lock, err := state.Acquire(synkDir)
	if errors.Is(err, state.ErrLocked) {
		r.Status = state.Busy
		r.Messages = append(r.Messages, state.Message{Code: MsgLocked})
		return r // do not overwrite the status of the running pass
	}
	if err != nil {
		return fail(r, state.Error, MsgGitError, "", err)
	}
	defer lock.Release()

	r = e.syncLocked(ctx, dir, gitDir, r)
	prev, err := state.Load(synkDir)
	if err != nil || !state.Same(prev, r) {
		_ = state.AppendLog(synkDir, r) // only when something changed, so the log stays small
	}
	if err == nil {
		_ = e.notify(ctx, dir, synkDir, prev, r) // notifications must never fail a pass
	}
	_ = state.Save(synkDir, r)
	return r
}

// openRepo checks that dir is an existing folder at the top of its own repository and
// returns its git directory. Without this check, a folder whose .git went missing would
// let git find an enclosing repository, and synk would commit into the wrong one.
func (e Engine) openRepo(ctx context.Context, dir string) (gitDir, msg string, err error) {
	if _, err := os.Stat(dir); err != nil {
		return "", MsgFolderMissing, err
	}
	top, err := e.run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", MsgNotASynkFolder, err
	}
	a, err1 := os.Stat(strings.TrimSpace(top))
	b, err2 := os.Stat(dir)
	if err1 != nil || err2 != nil || !os.SameFile(a, b) {
		return "", MsgNotASynkFolder, fmt.Errorf("%s is not the top folder of a repository (found %s)", dir, strings.TrimSpace(top))
	}
	out, err := e.run(ctx, dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", MsgNotASynkFolder, err
	}
	return strings.TrimSpace(out), "", nil
}

func (e Engine) syncLocked(ctx context.Context, dir, gitDir string, r state.Result) state.Result {
	// Preconditions.
	if op := foreignOperation(gitDir); op != "" {
		r.Status = state.Busy
		r.Messages = append(r.Messages, state.Message{Code: MsgForeignOperation, Detail: op})
		return r
	}
	cfg, err := e.localConfig(ctx, dir)
	if err != nil {
		return fail(r, state.Error, MsgGitError, "", err)
	}
	if cfg.get("synk.paused") == "true" {
		r.Status = state.Paused
		r.Messages = append(r.Messages, state.Message{Code: MsgPausedByUser})
		return r
	}
	branch := cfg.get("synk.branch")
	current, _ := e.run(ctx, dir, "symbolic-ref", "--short", "-q", "HEAD")
	current = strings.TrimSpace(current)
	if branch == "" || current != branch {
		r.Status = state.Paused
		r.Messages = append(r.Messages, state.Message{Code: MsgNotOnSyncBranch, Detail: current})
		return r
	}
	for _, kv := range append(repoSettings(), lfsSettings()...) {
		if cfg.get(kv[0]) != kv[1] {
			if _, err := e.run(ctx, dir, "config", kv[0], kv[1]); err != nil {
				return fail(r, state.Error, MsgGitError, "", err)
			}
		}
	}
	// Without LFS filters, binary files would be checked out as pointer files and
	// committed back without LFS; stop instead (I7).
	if err := e.ensureLFS(ctx, dir, cfg); err != nil {
		return fail(r, state.Error, MsgGitLFSMissing, "", err)
	}
	if err := e.ensureCredentialHelper(ctx, dir, cfg); err != nil {
		return fail(r, state.Error, MsgGitError, "", err)
	}
	readOnly := cfg.get("synk.readonly") == "true"

	synkDir := filepath.Join(gitDir, "synk")

	// 0. Finish incoming changes that waited for files to be closed (architecture 6.3).
	deferredMsgs, stillDeferred, err := e.processDeferred(ctx, dir, synkDir)
	if err != nil {
		return fail(r, state.Error, MsgGitError, "", err)
	}
	r.Messages = append(r.Messages, deferredMsgs...)

	// Shared settings as committed before this pass (.synchronik.json).
	startHead, err := e.revParse(ctx, dir, "HEAD")
	if err != nil {
		return fail(r, state.Error, MsgGitError, "", err)
	}
	settings, settingsMsgs := e.sharedSettings(ctx, dir, startHead)
	r.Messages = append(r.Messages, settingsMsgs...)

	// 1. Commit local changes that have settled. A read-only folder never commits;
	// its local changes stay in the folder and are reported (F14).
	var problems []state.Message
	if readOnly {
		problems, err = e.readOnlyChanges(ctx, dir, stillDeferred)
	} else {
		problems, err = e.commitLocal(ctx, dir, synkDir, stillDeferred, settings, deferredMsgs)
	}
	if err != nil {
		return fail(r, state.Error, MsgGitError, "", err)
	}
	r.Messages = append(r.Messages, problems...)

	// 2.–4. Integrate with the server; retry when a push is rejected because someone was faster.
	for attempt := 1; ; attempt++ {
		act, res, done := e.integrate(ctx, dir, synkDir, branch, readOnly, r)
		if done {
			return res
		}
		r = res
		if act != plan.ActPush && act != plan.ActMerge {
			break
		}
		rejected, err := e.push(ctx, dir, branch)
		if err != nil {
			status, code := remoteFailure(err)
			return e.withHead(ctx, dir, fail(r, status, code, "", err))
		}
		if !rejected {
			break
		}
		if attempt == maxPushAttempts {
			r.Status = state.Problem
			r.Messages = append(r.Messages, state.Message{Code: MsgPushRejected})
			return e.withHead(ctx, dir, r)
		}
	}

	// Open conflicted copies keep the status at "conflict" until the user deletes or renames them.
	var created []state.Message
	for _, m := range r.Messages {
		if m.Code == MsgConflictCopyCreated {
			created = append(created, m)
		}
	}
	open, err := e.openConflicts(ctx, dir, created)
	if err != nil {
		return fail(r, state.Error, MsgGitError, "", err)
	}
	r.Messages = append(r.Messages, open...)
	if head, err := e.revParse(ctx, dir, "HEAD"); err == nil {
		r.Messages = append(r.Messages, e.settingsChangeMessages(ctx, dir, startHead, head)...)
	}

	e.pruneLFS(ctx, dir, synkDir)

	switch {
	case len(created) > 0 || len(open) > 0:
		r.Status = state.Conflict
	case hasCode(r.Messages, MsgCaseCollision, MsgDeletionsHeld, MsgUpdateBlocked, MsgRepoSettingsInvalid) || hasProblemCode(problems):
		r.Status = state.Problem
	case hasCode(r.Messages, MsgUpdateDeferred, MsgWaitingForQuiet, MsgStaleSaveMerged):
		r.Status = state.Pending
	default:
		r.Status = state.Synced
	}
	return e.withHead(ctx, dir, r)
}

// hasProblemCode reports messages from commitLocal that need the user (not just waiting;
// local changes in a read-only folder are a note: everything else still arrives).
func hasProblemCode(msgs []state.Message) bool {
	for _, m := range msgs {
		switch m.Code {
		case MsgWaitingForQuiet, MsgStaleSaveMerged, MsgConflictCopyCreated, MsgReadOnlyLocalChanges:
		default:
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func hasCode(msgs []state.Message, codes ...string) bool {
	for _, m := range msgs {
		for _, c := range codes {
			if m.Code == c {
				return true
			}
		}
	}
	return false
}

func (e Engine) withHead(ctx context.Context, dir string, r state.Result) state.Result {
	r.Head, _ = e.revParse(ctx, dir, "HEAD")
	return r
}

func fail(r state.Result, status, code, path string, err error) state.Result {
	if git.IsIndexLocked(err) { // another program is working in the folder (L9)
		r.Status = state.Busy
		r.Messages = append(r.Messages, state.Message{Code: MsgForeignOperation, Detail: "index.lock"})
		return r
	}
	r.Status = status
	r.Messages = append(r.Messages, state.Message{Code: code, Path: path, Detail: err.Error()})
	return r
}

// foreignOperation returns the name of a git operation in progress (L9), or "".
func foreignOperation(gitDir string) string {
	for _, name := range []string{"index.lock", "MERGE_HEAD", "rebase-merge", "rebase-apply", "CHERRY_PICK_HEAD", "REVERT_HEAD", "BISECT_LOG"} {
		if _, err := os.Stat(filepath.Join(gitDir, name)); err == nil {
			return name
		}
	}
	return ""
}

// readOnlyChanges reports local changes in a read-only folder; they cannot be sent.
func (e Engine) readOnlyChanges(ctx context.Context, dir string, deferred map[string]bool) ([]state.Message, error) {
	out, err := e.run(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	n := 0
	for _, c := range git.ParseStatusZ(out) {
		if !deferred[c.Path] {
			n++
		}
	}
	if n == 0 {
		return nil, nil
	}
	return []state.Message{{Code: MsgReadOnlyLocalChanges, Detail: strconv.Itoa(n)}}, nil
}

// commitLocal stages all acceptable local changes and commits them.
// It returns messages for changes that were held back.
// copyMsgs are conflicted copies created earlier in the pass (deferred updates): they are
// committed right away, with their explanation.
func (e Engine) commitLocal(ctx context.Context, dir, synkDir string, deferred map[string]bool, settings plan.RepoSettings, copyMsgs []state.Message) ([]state.Message, error) {
	out, err := e.run(ctx, dir, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var changes []git.StatusEntry
	for _, c := range git.ParseStatusZ(out) {
		if !deferred[c.Path] {
			changes = append(changes, c)
		}
	}
	if len(changes) == 0 {
		return nil, nil
	}
	tracked, err := e.trackedFiles(ctx, dir)
	if err != nil {
		return nil, err
	}

	sel := plan.SelectStageable(changes, tracked, utf16Len(dir))
	var msgs []state.Message
	for _, p := range sel.Problems {
		msgs = append(msgs, state.Message{Code: p.Code, Path: p.Path, Detail: p.Detail})
	}

	// Only files that have been left alone for the quiet time (A8).
	ready, stamps, waiting, readyAt := e.settledPaths(dir, sel.Stage, e.quietTime(ctx, dir))
	for _, m := range copyMsgs {
		if m.Code == MsgConflictCopyCreated && contains(sel.Stage, m.Detail) && !contains(ready, m.Detail) {
			ready = append(ready, m.Detail) // synk made it from a finished save: no need to wait
			waiting--
		}
	}

	// A moved file goes together with its deletion, as one rename (plan.PairMoves).
	if pairs, err := e.moves(ctx, dir, sel.Stage, tracked); err != nil {
		return msgs, err
	} else if len(pairs) > 0 {
		var delta int
		ready, delta = plan.ApplyMoves(ready, pairs)
		waiting += delta
		for _, deleted := range pairs {
			delete(stamps, deleted)
		}
		for added := range pairs {
			if !contains(ready, added) {
				delete(stamps, added)
			}
		}
	}

	// Files above the size limit of the repository stay local (F10).
	kept := ready[:0]
	for _, p := range ready {
		if st, ok := stamps[p]; ok && st.size > settings.MaxFileSize {
			msgs = append(msgs, state.Message{Code: MsgFileTooLarge, Path: p,
				Detail: plan.FormatSize(st.size) + " > " + plan.FormatSize(settings.MaxFileSize)})
			delete(stamps, p)
			continue
		}
		kept = append(kept, p)
	}
	ready = kept

	// Saves based on an older version than the one synk wrote (architecture 6.3).
	ready, staleMsgs, err := e.handleStaleSaves(ctx, dir, synkDir, ready, stamps)
	msgs = append(msgs, staleMsgs...)
	if err != nil {
		return msgs, err
	}
	for p := range stamps {
		if !contains(ready, p) {
			delete(stamps, p)
		}
	}
	if err := e.stage(ctx, dir, ready); err != nil {
		return msgs, err
	}
	// A file that changed while it was being added is tried again in the next pass.
	var changed []string
	for p, st := range stamps {
		if fi, err := os.Lstat(abs(dir, p)); err != nil || fi.Size() != st.size || !fi.ModTime().Equal(st.mod) {
			changed = append(changed, p)
		}
	}
	if len(changed) > 0 {
		if err := e.unstage(ctx, dir, changed); err != nil {
			return msgs, err
		}
		waiting += len(changed)
	}
	if waiting > 0 {
		msgs = append(msgs, state.Message{Code: MsgWaitingForQuiet, Detail: strconv.Itoa(waiting),
			Params: map[string]string{"until": readyAt.Format(time.RFC3339)}})
	}

	// Deletions always go into a commit of their own, so they can be held back (F13).
	ns, err := e.stagedChanges(ctx, dir)
	if err != nil {
		return msgs, err
	}
	deleted, other := plan.SplitDeletions(ns)
	if len(deleted) > 0 {
		if err := e.unstage(ctx, dir, deleted); err != nil {
			return msgs, err
		}
	}
	if len(other) > 0 {
		inCommit := map[string]bool{}
		for _, n := range other {
			inCommit[n.Path] = true
		}
		msg := plan.CommitMessage(plan.CountChanges(other).Subject(), plan.KindChanges, e.Host, e.Version,
			conflictTrailers(append(copyMsgs, msgs...), inCommit)...)
		if _, err := e.runIn(ctx, dir, msg, "commit", "-q", "--no-verify", "-F", "-"); err != nil {
			return msgs, err
		}
	}
	if len(deleted) == 0 {
		return msgs, nil
	}
	threshold := plan.DeleteThreshold(e.configGet(ctx, dir, "synk.deleteThreshold"))
	if plan.HoldDeletions(len(deleted), threshold) {
		msgs = append(msgs, state.Message{Code: MsgDeletionsHeld, Detail: strconv.Itoa(len(deleted))})
		return msgs, nil
	}
	return msgs, e.commitDeletions(ctx, dir, deleted)
}

// moves finds moved files among the paths to stage: deleted tracked files and new files
// with the same content. Returns new path -> deleted path.
func (e Engine) moves(ctx context.Context, dir string, paths, tracked []string) (map[string]string, error) {
	isTracked := map[string]bool{}
	for _, p := range tracked {
		isTracked[p] = true
	}
	var gone, fresh []string
	for _, p := range paths {
		fi, err := os.Lstat(abs(dir, p))
		switch {
		case err != nil && isTracked[p]:
			gone = append(gone, p)
		case err == nil && fi.Mode().IsRegular() && !isTracked[p] && !strings.ContainsAny(p, "\n\r"):
			fresh = append(fresh, p)
		}
	}
	if len(gone) == 0 || len(fresh) == 0 {
		return nil, nil
	}
	// Content of the deleted files: their entries in the index (as committed).
	isGone := map[string]bool{}
	for _, p := range gone {
		isGone[p] = true
	}
	out, err := e.run(ctx, dir, "ls-files", "-s", "-z")
	if err != nil {
		return nil, err
	}
	deleted := map[string]string{}
	for _, rec := range strings.Split(out, "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		if f := strings.Fields(meta); ok && isGone[path] && len(f) == 3 && f[2] == "0" {
			deleted[path] = f[1]
		}
	}
	// Content of the new files as git would store it (with filters, e.g. the LFS pointer).
	out, err = e.runIn(ctx, dir, strings.Join(fresh, "\n")+"\n", "hash-object", "--stdin-paths")
	if err != nil {
		return nil, err
	}
	oids := strings.Fields(out)
	if len(oids) != len(fresh) {
		return nil, nil
	}
	added := map[string]string{}
	for i, p := range fresh {
		added[p] = oids[i]
	}
	return plan.PairMoves(deleted, added), nil
}

// commitDeletions commits the removal of the given (missing) files in a commit of their own.
func (e Engine) commitDeletions(ctx context.Context, dir string, paths []string) error {
	if err := e.stage(ctx, dir, paths); err != nil {
		return err
	}
	ns, err := e.stagedChanges(ctx, dir)
	if err != nil {
		return err
	}
	deleted, _ := plan.SplitDeletions(ns)
	if len(deleted) == 0 {
		return nil
	}
	msg := plan.CommitMessage(fmt.Sprintf("synk: %d deleted", len(deleted)), plan.KindDeletions, e.Host, e.Version)
	_, err = e.runIn(ctx, dir, msg, "commit", "-q", "--no-verify", "-F", "-")
	return err
}

func (e Engine) trackedFiles(ctx context.Context, dir string) ([]string, error) {
	out, err := e.run(ctx, dir, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	var tracked []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			tracked = append(tracked, p)
		}
	}
	return tracked, nil
}

// stage adds the current state of paths (including their removal) to the index.
// Removed files go through "git rm --ignore-unmatch": "git add" fails for a path that is
// neither in the folder nor in the index any more, e.g. after another tool's "git mv"
// staged a rename (F28).
func (e Engine) stage(ctx context.Context, dir string, paths []string) error {
	var present, gone []string
	for _, p := range paths {
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p))); err == nil {
			present = append(present, p)
		} else {
			gone = append(gone, p)
		}
	}
	if len(gone) > 0 {
		stdin := strings.Join(gone, "\x00") + "\x00"
		if _, err := e.runIn(ctx, dir, stdin, "--literal-pathspecs", "rm", "-q", "-r", "--cached", "--ignore-unmatch", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
			return err
		}
	}
	if len(present) > 0 {
		stdin := strings.Join(present, "\x00") + "\x00"
		if _, err := e.runIn(ctx, dir, stdin, "--literal-pathspecs", "add", "-A", "--pathspec-from-file=-", "--pathspec-file-nul"); err != nil {
			return err
		}
	}
	return nil
}

// unstage resets the index entries of paths to HEAD; the work tree is not touched.
func (e Engine) unstage(ctx context.Context, dir string, paths []string) error {
	stdin := strings.Join(paths, "\x00") + "\x00"
	if head, err := e.revParse(ctx, dir, "HEAD"); err != nil {
		return err
	} else if head == "" { // nothing committed yet: just drop them from the index
		_, err := e.runIn(ctx, dir, stdin, "--literal-pathspecs", "rm", "-q", "--cached", "--ignore-unmatch", "--pathspec-from-file=-", "--pathspec-file-nul")
		return err
	}
	_, err := e.runIn(ctx, dir, stdin, "--literal-pathspecs", "reset", "-q", "--pathspec-from-file=-", "--pathspec-file-nul")
	return err
}

// settledPaths filters paths to those that may be committed now and records size and
// modification time of the files, to detect changes during "git add". next is the
// earliest time a waiting path may become ready (zero if none waits).
func (e Engine) settledPaths(dir string, paths []string, quiet time.Duration) (ready []string, stamps map[string]stamp, waiting int, next time.Time) {
	now := time.Now()
	stamps = map[string]stamp{}
	wait := func(at time.Time) {
		waiting++
		if !at.After(now) { // being written, or a deletion: look again soon
			at = now.Add(min(quiet, 10*time.Second))
		}
		if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	for _, p := range paths {
		q := quiet
		if e.sendNow.has(p) { // "synk push": the user says the file is done (8b)
			q = 0
		}
		fi, err := os.Lstat(abs(dir, p))
		if err == nil {
			if !settled(fi, abs(dir, p), now, q) {
				wait(fsx.ChangeTime(fi).Add(q))
				continue
			}
			stamps[p] = stamp{fi.Size(), fi.ModTime()}
		} else if !deletionSettled(dir, p, now, q) {
			wait(time.Time{})
			continue
		}
		ready = append(ready, p)
	}
	return ready, stamps, waiting, next
}

// stagedChanges lists what is staged relative to HEAD, with rename detection.
func (e Engine) stagedChanges(ctx context.Context, dir string) ([]git.NameStatus, error) {
	if _, err := e.run(ctx, dir, "diff", "--cached", "--quiet"); err == nil {
		return nil, nil
	} else if git.ExitCode(err) != 1 {
		return nil, err
	}
	out, err := e.run(ctx, dir, "diff", "--cached", "--name-status", "-z", "-M")
	if err != nil {
		return nil, err
	}
	return git.ParseNameStatusZ(out), nil
}

// integrate brings local and remote together (fetch, decide, fast-forward or merge).
// done=true means the pass ends with res; otherwise act says whether a push is needed.
// A read-only folder only fast-forwards: local commits are neither merged nor pushed.
func (e Engine) integrate(ctx context.Context, dir, synkDir, branch string, readOnly bool, r state.Result) (act plan.Action, res state.Result, done bool) {
	remoteRef := "refs/remotes/origin/" + branch
	incomingRef := "refs/synk/incoming/" + branch

	lsOut, err := e.run(ctx, dir, "ls-remote", "--heads", "origin", "refs/heads/"+branch)
	if err != nil {
		status, code := remoteFailure(err)
		return 0, e.withHead(ctx, dir, fail(r, status, code, "", err)), true
	}
	serverHead := ""
	if f := strings.Fields(lsOut); len(f) > 0 {
		serverHead = f[0]
	}
	oldRemote, err := e.revParse(ctx, dir, remoteRef)
	if err != nil {
		return 0, fail(r, state.Error, MsgGitError, "", err), true
	}

	// Fetch only if the server has something new. Fetch into a private ref first,
	// so a rewritten remote history never replaces what we know (I6). The empty
	// --refmap stops git from also updating refs/remotes/origin/* on its own.
	newRemote := oldRemote
	if serverHead != "" && serverHead != oldRemote {
		if _, err := e.run(ctx, dir, "fetch", "-q", "--no-tags", "--refmap=", "origin", "+refs/heads/"+branch+":"+incomingRef); err != nil {
			status, code := remoteFailure(err)
			return 0, e.withHead(ctx, dir, fail(r, status, code, "", err)), true
		}
		incoming, err := e.revParse(ctx, dir, incomingRef)
		if err != nil {
			return 0, fail(r, state.Error, MsgGitError, "", err), true
		}
		if oldRemote != "" {
			ok, err := e.isAncestor(ctx, dir, oldRemote, incoming)
			if err != nil {
				return 0, fail(r, state.Error, MsgGitError, "", err), true
			}
			if !ok {
				r.Status = state.HistoryRewritten
				r.Messages = append(r.Messages, state.Message{Code: MsgHistoryRewritten})
				return plan.ActHalt, e.withHead(ctx, dir, r), true
			}
		}
		if _, err := e.run(ctx, dir, "update-ref", remoteRef, incoming); err != nil {
			return 0, fail(r, state.Error, MsgGitError, "", err), true
		}
		newRemote = incoming
	}

	local, err := e.revParse(ctx, dir, "HEAD")
	if err != nil {
		return 0, fail(r, state.Error, MsgGitError, "", err), true
	}
	rel := plan.Relation{
		LocalUnborn:         local == "",
		RemoteExists:        newRemote != "",
		Same:                local != "" && local == newRemote,
		HadOldRemote:        oldRemote != "",
		OldRemoteIsAncestor: true, // checked above against the incoming ref
	}
	if serverHead == "" && oldRemote != "" {
		rel.RemoteExists = false // branch deleted on the server
	}
	if local != "" && newRemote != "" && local != newRemote {
		if rel.LocalBehind, err = e.isAncestor(ctx, dir, local, newRemote); err != nil {
			return 0, fail(r, state.Error, MsgGitError, "", err), true
		}
		if rel.LocalAhead, err = e.isAncestor(ctx, dir, newRemote, local); err != nil {
			return 0, fail(r, state.Error, MsgGitError, "", err), true
		}
	}

	act = plan.DecideIntegration(rel)
	if readOnly && (act == plan.ActPush || act == plan.ActMerge) {
		r.Status = state.Problem
		r.Messages = append(r.Messages, state.Message{Code: MsgReadOnlyLocalCommits})
		return act, e.withHead(ctx, dir, r), true
	}
	switch act {
	case plan.ActHalt:
		r.Status = state.HistoryRewritten
		r.Messages = append(r.Messages, state.Message{Code: MsgHistoryRewritten})
		return act, e.withHead(ctx, dir, r), true
	case plan.ActFastForward:
		msgs, err := e.updateWorkTree(ctx, dir, synkDir, newRemote)
		r.Messages = append(r.Messages, msgs...)
		if err != nil {
			r.Status = state.Problem
			r.Messages = append(r.Messages, state.Message{Code: MsgUpdateBlocked, Detail: errText(err)})
			return act, e.withHead(ctx, dir, r), true
		}
	case plan.ActMerge:
		res, stop := e.merge(ctx, dir, synkDir, remoteRef, r)
		if stop {
			return act, res, true
		}
		r = res
	}
	return act, r, false
}

// merge creates a merge commit of HEAD and the remote without touching the work tree
// first (merge-tree), resolving conflicts into conflicted copies, then moves HEAD to it
// with a fast-forward. Git refuses the fast-forward rather than overwrite unsaved files (I2).
func (e Engine) merge(ctx context.Context, dir, synkDir, remoteRef string, r state.Result) (state.Result, bool) {
	m, err := e.resolveMerge(ctx, dir, filepath.Dir(synkDir), "HEAD", remoteRef)
	if err != nil {
		return fail(r, state.Error, MsgGitError, "", err), true
	}
	r.Messages = append(r.Messages, m.copies...)
	r.Messages = append(r.Messages, m.messages...)

	var msg string
	if n := len(m.copies); n > 0 {
		subject := "synk: merge, 1 conflict copy"
		if n > 1 {
			subject = fmt.Sprintf("synk: merge, %d conflict copies", n)
		}
		trailers := append([]string{fmt.Sprintf("Synk-Conflicts: %d", n)}, conflictTrailers(m.copies, nil)...)
		msg = plan.CommitMessage(subject, plan.KindConflict, e.Host, e.Version, trailers...)
	} else {
		msg = plan.CommitMessage("synk: merge", plan.KindMerge, e.Host, e.Version)
	}
	commitOut, err := e.runIn(ctx, dir, msg, "commit-tree", m.tree, "-p", "HEAD", "-p", remoteRef, "-F", "-")
	if err != nil {
		return fail(r, state.Error, MsgGitError, "", err), true
	}
	commit := strings.TrimSpace(commitOut)
	msgs, err := e.updateWorkTree(ctx, dir, synkDir, commit)
	r.Messages = append(r.Messages, msgs...)
	if err != nil {
		r.Status = state.Problem
		r.Messages = append(r.Messages, state.Message{Code: MsgUpdateBlocked, Detail: errText(err)})
		return e.withHead(ctx, dir, r), true
	}
	return r, false
}

// push pushes HEAD to the sync branch. rejected=true means someone else pushed first.
func (e Engine) push(ctx context.Context, dir, branch string) (rejected bool, err error) {
	_, err = e.run(ctx, dir, "push", "-q", "origin", "HEAD:refs/heads/"+branch)
	if err == nil {
		return false, nil
	}
	var ge *git.Error
	if errors.As(err, &ge) {
		s := ge.Stderr
		if plan.ClassifyRemoteError(s) != plan.RemoteUnreachable {
			return false, err // no rights or no login: trying again does not help
		}
		if strings.Contains(s, "rejected") || strings.Contains(s, "non-fast-forward") || strings.Contains(s, "fetch first") {
			return true, nil
		}
	}
	return false, err
}

func errText(err error) string {
	var ge *git.Error
	if errors.As(err, &ge) {
		return strings.TrimSpace(ge.Stderr)
	}
	return fmt.Sprint(err)
}
