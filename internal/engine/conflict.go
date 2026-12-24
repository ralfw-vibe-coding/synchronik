package engine

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"synchronik/internal/git"
	"synchronik/internal/names"
	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// Message codes of conflict handling (stable, part of the status interface).
const (
	MsgConflictCopyCreated = "conflict_copy_created" // path: original, detail: copy
	MsgConflictCopyOpen    = "conflict_copy_open"    // path: copy, detail: original
	MsgModifiedFileKept    = "modified_file_kept"    // path: changed on one side, deleted on the other; info only
	MsgCaseCollision       = "case_collision"        // detail: colliding folder names
)

// mergeResult is a conflict-free tree for the merge of HEAD and the remote.
type mergeResult struct {
	tree     string
	copies   []state.Message // conflict_copy_created
	messages []state.Message // other notes
}

// resolveMerge merges HEAD and remote without touching the work tree. Conflicts are
// resolved into conflicted copies (architecture 6.4/6.5) in a temporary index.
func (e Engine) resolveMerge(ctx context.Context, dir, gitDir, local, remote string) (mergeResult, error) {
	out, err := e.run(ctx, dir, "merge-tree", "--write-tree", "-z", "--no-messages", "--allow-unrelated-histories", local, remote)
	if err != nil && git.ExitCode(err) != 1 {
		return mergeResult{}, err
	}
	merged, entries, err := plan.ParseMergeTreeZ(out)
	if err != nil {
		return mergeResult{}, err
	}

	localFiles, err := e.treeFiles(ctx, dir, local)
	if err != nil {
		return mergeResult{}, err
	}
	remoteFiles, err := e.treeFiles(ctx, dir, remote)
	if err != nil {
		return mergeResult{}, err
	}
	inLocal := func(p string) bool { return localFiles[p] }
	inRemote := func(p string) bool { return remoteFiles[p] }
	res := plan.ResolveConflicts(entries, inLocal, inRemote)

	// Work in a private index, so the user's index stays untouched.
	idx := filepath.Join(gitDir, "synk", "merge-index")
	_ = os.Remove(idx)
	defer os.Remove(idx)
	g := e.Git
	g.Env = append(append([]string{}, g.Env...), "GIT_INDEX_FILE="+idx)
	ix := Engine{Git: g, Version: e.Version, Host: e.Host}

	if _, err := ix.run(ctx, dir, "read-tree", merged); err != nil {
		return mergeResult{}, err
	}
	if err := ix.removeFromIndex(ctx, dir, res.Remove); err != nil {
		return mergeResult{}, err
	}
	if err := ix.addToIndex(ctx, dir, res.Place); err != nil {
		return mergeResult{}, err
	}

	// Names that differ only in case or normalization (A18).
	current, err := ix.indexFiles(ctx, dir)
	if err != nil {
		return mergeResult{}, err
	}
	moves, dirGroups := plan.CaseCollisionMoves(sortedKeys(current), inRemote)
	for _, p := range moves {
		res.Copies = append(res.Copies, plan.Copy{Orig: p, Side: plan.Local, Blob: current[p]})
	}
	if err := ix.removeFromIndex(ctx, dir, moves); err != nil {
		return mergeResult{}, err
	}
	var mr mergeResult
	for _, g := range dirGroups {
		mr.messages = append(mr.messages, state.Message{Code: MsgCaseCollision, Detail: strings.Join(g, ", ")})
	}
	for _, p := range res.Kept {
		mr.messages = append(mr.messages, state.Message{Code: MsgModifiedFileKept, Path: p})
	}

	// Conflicted copies with unique names.
	if len(res.Copies) > 0 {
		current, err = ix.indexFiles(ctx, dir)
		if err != nil {
			return mergeResult{}, err
		}
		taken := takenNames(sortedKeys(current))
		var place []plan.Placement
		for _, c := range res.Copies {
			commit := local
			if c.Side == plan.Remote {
				commit = remote
			}
			when, who, err := e.versionInfo(ctx, dir, commit, c.Orig)
			if err != nil {
				return mergeResult{}, err
			}
			name := plan.ConflictCopyName(c.Orig, when, who, 1)
			for n := 2; taken.has(name); n++ {
				name = plan.ConflictCopyName(c.Orig, when, who, n)
			}
			taken.add(name)
			place = append(place, plan.Placement{Path: name, Blob: c.Blob})
			mr.copies = append(mr.copies, state.Message{Code: MsgConflictCopyCreated, Path: c.Orig, Detail: name})
		}
		if err := ix.addToIndex(ctx, dir, place); err != nil {
			return mergeResult{}, err
		}
	}

	if len(res.Remove) == 0 && len(moves) == 0 {
		mr.tree = merged
		return mr, nil
	}
	tree, err := ix.run(ctx, dir, "write-tree")
	if err != nil {
		return mergeResult{}, err
	}
	mr.tree = strings.TrimSpace(tree)
	return mr, nil
}

// treeFiles lists all files of a commit.
func (e Engine) treeFiles(ctx context.Context, dir, commit string) (map[string]bool, error) {
	out, err := e.run(ctx, dir, "ls-tree", "-r", "-z", "--name-only", commit)
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			files[p] = true
		}
	}
	return files, nil
}

// indexFiles lists the stage-0 entries of the (private) index.
func (e Engine) indexFiles(ctx context.Context, dir string) (map[string]plan.Blob, error) {
	out, err := e.run(ctx, dir, "ls-files", "-s", "-z")
	if err != nil {
		return nil, err
	}
	files := map[string]plan.Blob{}
	for _, f := range strings.Split(out, "\x00") {
		meta, p, ok := strings.Cut(f, "\t")
		parts := strings.Fields(meta)
		if !ok || len(parts) != 3 {
			continue
		}
		files[p] = plan.Blob{Mode: parts[0], OID: parts[1]}
	}
	return files, nil
}

func (e Engine) removeFromIndex(ctx context.Context, dir string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := e.runIn(ctx, dir, strings.Join(paths, "\x00")+"\x00", "update-index", "-z", "--force-remove", "--stdin")
	return err
}

func (e Engine) addToIndex(ctx context.Context, dir string, place []plan.Placement) error {
	if len(place) == 0 {
		return nil
	}
	var b strings.Builder
	for _, p := range place {
		fmt.Fprintf(&b, "%s %s\t%s\x00", p.Blob.Mode, p.Blob.OID, p.Path)
	}
	_, err := e.runIn(ctx, dir, b.String(), "update-index", "-z", "--index-info")
	return err
}

// versionInfo returns commit time and author of the last change to p in commit's history,
// i.e. who saved the version that goes into a conflicted copy, and when.
func (e Engine) versionInfo(ctx context.Context, dir, commit, p string) (time.Time, string, error) {
	out, err := e.run(ctx, dir, "--literal-pathspecs", "log", "-1", "--format=%ct%x00%an", commit, "--", p)
	if err != nil {
		return time.Time{}, "", err
	}
	if strings.TrimSpace(out) == "" {
		if out, err = e.run(ctx, dir, "log", "-1", "--format=%ct%x00%an", commit); err != nil {
			return time.Time{}, "", err
		}
	}
	ts, who, _ := strings.Cut(strings.TrimSpace(out), "\x00")
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return time.Time{}, "", fmt.Errorf("unexpected log output %q", out)
	}
	return time.Unix(sec, 0).Local(), who, nil
}

// takenSet holds the fold keys of all files and folders, so a new name collides
// neither with a file nor with a folder, regardless of case.
type takenSet map[string]bool

func takenNames(files []string) takenSet {
	t := takenSet{}
	for _, f := range files {
		t.add(f)
	}
	return t
}

func (t takenSet) add(p string) {
	for ; p != "." && p != "/" && p != ""; p = path.Dir(p) {
		t[names.FoldKey(p)] = true
	}
}

func (t takenSet) has(p string) bool { return t[names.FoldKey(p)] }

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// openConflicts lists the conflicted copies in HEAD as messages, except those just created.
func (e Engine) openConflicts(ctx context.Context, dir string, skip []state.Message) ([]state.Message, error) {
	head, err := e.revParse(ctx, dir, "HEAD")
	if err != nil || head == "" {
		return nil, err
	}
	files, err := e.treeFiles(ctx, dir, head)
	if err != nil {
		return nil, err
	}
	created := map[string]bool{}
	for _, m := range skip {
		created[m.Detail] = true
	}
	open := plan.OpenConflicts(sortedKeys(files))
	var msgs []state.Message
	for _, orig := range sortedKeys(open) {
		for _, c := range open[orig] {
			if !created[c] {
				msgs = append(msgs, state.Message{Code: MsgConflictCopyOpen, Path: c, Detail: orig})
			}
		}
	}
	return msgs, nil
}

// Conflicts returns the open conflicted copies of the repository in dir, grouped by original.
func (e Engine) Conflicts(ctx context.Context, dir string) (map[string][]string, error) {
	head, err := e.revParse(ctx, dir, "HEAD")
	if err != nil || head == "" {
		return nil, err
	}
	files, err := e.treeFiles(ctx, dir, head)
	if err != nil {
		return nil, err
	}
	return plan.OpenConflicts(sortedKeys(files)), nil
}
