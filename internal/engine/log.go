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
	// git's own order (a merge before its parents, also within the same second). Plain
	// merges are dropped afterwards, so ask for more commits until the limit is filled.
	base := []string{"log", "-z", "--name-status", "-M100%", "--no-color", "--format=" + plan.ActivityLogFormat}
	if !o.Since.IsZero() {
		base = append(base, "--since="+o.Since.Format(time.RFC3339))
	}
	var entries []plan.ActivityEntry
	for n := o.Limit; ; n *= 2 {
		args := append([]string{}, base...)
		if o.Limit > 0 {
			args = append(args, "-n", strconv.Itoa(n))
		}
		out, err := e.run(ctx, dir, append(args, "HEAD", "--")...)
		if err != nil {
			return nil, err
		}
		entries = plan.ParseActivity(out)
		commits := strings.Count(out, "\x1e")
		if o.Limit <= 0 || len(entries) >= o.Limit || commits < n {
			break
		}
	}
	if o.Limit > 0 && len(entries) > o.Limit {
		entries = entries[:o.Limit]
	}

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
