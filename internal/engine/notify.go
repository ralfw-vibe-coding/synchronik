package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// Notifications are kept per folder in .git/synk: the pass appends to notifications.json
// (under the repository lock), "synk notifications --ignore" writes
// notifications-ignored.json. Two files, so ignoring never races with a pass.
const (
	noticesFile = "notifications.json"
	ignoredFile = "notifications-ignored.json"
)

// ignoreMarks says which notifications were ignored: all up to AllUpTo (an ID), and single IDs.
type ignoreMarks struct {
	AllUpTo string   `json:"all_up_to,omitempty"`
	IDs     []string `json:"ids,omitempty"`
}

// Notification is a notice of a folder as shown to the user. Notifications whose problem
// is resolved are not listed at all.
type Notification struct {
	plan.Notice
	Repo    string `json:"repo"`
	Ignored bool   `json:"ignored"`
}

// notify records what is new after a pass: messages that need the user and were not
// there before, and changes of others that arrived (if wanted, synk.notify).
func (e Engine) notify(ctx context.Context, dir, synkDir string, prev, r state.Result) error {
	notices := plan.ProblemNotices(msgs(prev.Messages), msgs(r.Messages), r.Time)
	if prev.Head != "" && r.Head != "" && prev.Head != r.Head {
		if want := plan.NotifyKinds(e.configGet(ctx, dir, "synk.notify")); len(want) > 0 {
			out, err := e.run(ctx, dir, "log", "-z", "--name-status", "-M100%", "--no-color", "--format="+plan.ActivityLogFormat, prev.Head+".."+r.Head, "--")
			if err == nil {
				notices = append(notices, plan.ChangeNotices(plan.ParseActivity(out), e.configGet(ctx, dir, "user.email"), want)...)
			}
		}
	}
	if len(notices) == 0 {
		return nil
	}
	list, err := loadNotices(synkDir)
	if err != nil {
		return err
	}
	base := time.Now().UnixNano()
	for i := range notices {
		notices[i].ID = strconv.FormatInt(base+int64(i), 10) // arrival order, unique per folder
	}
	list = plan.PruneNotices(append(list, notices...), time.Now())
	return writeJSON(filepath.Join(synkDir, noticesFile), list)
}

func msgs(in []state.Message) []plan.Msg {
	out := make([]plan.Msg, len(in))
	for i, m := range in {
		out[i] = plan.Msg{Code: m.Code, Path: m.Path, Detail: m.Detail, Params: m.Params}
	}
	return out
}

// Notifications lists the notifications of the folder, newest first, without those whose
// problem is resolved by now. Whether it is resolved comes from the last complete pass:
// a conflict resolved on another computer disappears here with the pass that brings it.
func (e Engine) Notifications(ctx context.Context, dir string) ([]Notification, error) {
	gitDir, msg, err := e.openRepo(ctx, dir)
	if msg != "" {
		return nil, err
	}
	synkDir := filepath.Join(gitDir, "synk")
	list, err := loadNotices(synkDir)
	if err != nil {
		return nil, err
	}
	var marks ignoreMarks
	if err := readJSON(filepath.Join(synkDir, ignoredFile), &marks); err != nil {
		return nil, err
	}
	ignored := map[string]bool{}
	for _, id := range marks.IDs {
		ignored[id] = true
	}
	var current []plan.Msg
	last, err := state.Load(synkDir)
	complete := err == nil && (last.Status == state.Synced || last.Status == state.Pending || last.Status == state.Conflict || last.Status == state.Problem)
	if complete {
		current = msgs(last.Messages)
	}
	out := make([]Notification, 0, len(list))
	for _, n := range list {
		if complete && plan.Resolved(n, current) {
			continue
		}
		out = append(out, Notification{Notice: n, Repo: dir, Ignored: ignored[n.ID] || idUpTo(n.ID, marks.AllUpTo)})
	}
	return out, nil
}

// Ignore marks notifications of the folder as ignored; all of them if ids is empty.
// Unknown ids are skipped. It returns how many notifications were open before.
func (e Engine) Ignore(ctx context.Context, dir string, ids []string) (int, error) {
	list, err := e.Notifications(ctx, dir)
	if err != nil {
		return 0, err
	}
	gitDir, _, err := e.openRepo(ctx, dir)
	if err != nil {
		return 0, err
	}
	p := filepath.Join(gitDir, "synk", ignoredFile)
	var marks ignoreMarks
	if err := readJSON(p, &marks); err != nil {
		return 0, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	n := 0
	for _, x := range list {
		if !x.Ignored && (len(ids) == 0 || want[x.ID]) {
			n++
			if len(ids) > 0 {
				marks.IDs = append(marks.IDs, x.ID)
			}
		}
	}
	if len(ids) == 0 && len(list) > 0 {
		marks.AllUpTo, marks.IDs = list[0].ID, nil // newest first
	}
	// Forget marks of notifications that were pruned.
	known := map[string]bool{}
	for _, x := range list {
		known[x.ID] = true
	}
	kept := marks.IDs[:0]
	for _, id := range marks.IDs {
		if known[id] && !idUpTo(id, marks.AllUpTo) {
			kept = append(kept, id)
		}
	}
	marks.IDs = kept
	sort.Strings(marks.IDs)
	return n, writeJSON(p, marks)
}

// idUpTo compares IDs (decimal arrival times) numerically.
func idUpTo(id, upTo string) bool {
	if upTo == "" {
		return false
	}
	a, err1 := strconv.ParseInt(id, 10, 64)
	b, err2 := strconv.ParseInt(upTo, 10, 64)
	return err1 == nil && err2 == nil && a <= b
}

func loadNotices(synkDir string) ([]plan.Notice, error) {
	var list []plan.Notice
	return list, readJSON(filepath.Join(synkDir, noticesFile), &list)
}

// readJSON reads a JSON file; a missing file leaves v as it is.
func readJSON(p string, v any) error {
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// writeJSON writes a JSON file atomically.
func writeJSON(p string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
