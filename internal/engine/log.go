package engine

import (
	"context"
	"strconv"
	"strings"
	"time"

	"synchronik/internal/plan"
)

// LogOptions limit "synk log".
type LogOptions struct {
	Limit int       // at most this many commits (0: all)
	Since time.Time // only commits after this time (zero: no limit)
}

// Log returns the activity of a folder: the commits of its sync branch, newest first,
// with the changed files. Ordinary merges are left out (their changes have their own
// entries). Commits that are not on the server yet have Pushed false.
//
// Renames are detected only for unchanged files (-M100%): finding similar files would
// need the old file contents, which a partial clone loads from the server.
func (e Engine) Log(ctx context.Context, dir string, o LogOptions) ([]plan.ActivityEntry, error) {
	head, err := e.revParse(ctx, dir, "HEAD")
	if err != nil {
		return nil, err
	}
	if head == "" { // empty repository
		return []plan.ActivityEntry{}, nil
	}
	// Ordinary commits, and separately the merges that created conflicted copies, each
	// limited, so that the limit counts only entries that are shown.
	base := []string{"log", "-z", "--name-status", "-M100%", "--no-color", "--format=" + plan.ActivityLogFormat}
	if o.Limit > 0 {
		base = append(base, "-n", strconv.Itoa(o.Limit))
	}
	if !o.Since.IsZero() {
		base = append(base, "--since="+o.Since.Format(time.RFC3339))
	}
	var lists [][]plan.ActivityEntry
	for _, which := range [][]string{
		{"--no-merges"},
		{"--merges", "--grep=^Synk-Kind: " + plan.KindConflict + "$"},
	} {
		args := append(append(append([]string{}, base...), which...), "HEAD", "--")
		out, err := e.run(ctx, dir, args...)
		if err != nil {
			return nil, err
		}
		lists = append(lists, plan.ParseActivity(out))
	}
	entries := plan.MergeActivity(lists, o.Limit)

	unpushed := map[string]bool{}
	upstream := ""
	if branch, _ := e.run(ctx, dir, "config", "synk.branch"); strings.TrimSpace(branch) != "" {
		upstream, _ = e.revParse(ctx, dir, "refs/remotes/origin/"+strings.TrimSpace(branch))
	}
	rng := "HEAD"
	if upstream != "" {
		rng = upstream + "..HEAD"
	}
	if list, err := e.run(ctx, dir, "rev-list", rng, "--"); err == nil {
		for _, c := range strings.Fields(list) {
			unpushed[c] = true
		}
	}
	for i := range entries {
		entries[i].Repo = dir
		entries[i].Pushed = !unpushed[entries[i].Commit]
	}
	return entries, nil
}
