package plan

import (
	"sort"
	"strings"
	"time"
)

// Notifications (GUI: list and Dock badge). A notification is an event: something that
// needs the user appeared, or others changed files. It is open until the user ignores it
// or, for a problem, until the problem is gone (resolved here or on another computer).
// Ignoring does not resolve anything: an ignored conflict can still be resolved.

// Kinds of notifications.
const (
	NoticeProblem = "problem" // a message that needs the user appeared
	NoticeChanges = "changes" // someone else changed files
)

// Notice is one notification.
type Notice struct {
	ID         string            `json:"id"`
	Time       time.Time         `json:"time"`
	Kind       string            `json:"kind"`
	Code       string            `json:"code,omitempty"` // problem: message code
	Path       string            `json:"path,omitempty"`
	Detail     string            `json:"detail,omitempty"`
	Params     map[string]string `json:"params,omitempty"`
	Author     string            `json:"author,omitempty"` // changes: who
	Commit     string            `json:"commit,omitempty"`
	Added      int               `json:"added,omitempty"`
	Modified   int               `json:"modified,omitempty"`
	Deleted    int               `json:"deleted,omitempty"`
	Files      []ActivityFile    `json:"files,omitempty"` // the first few, for the list
	FilesTotal int               `json:"files_total,omitempty"`
}

// Msg is the part of a status message that decides about a notification.
type Msg struct {
	Code, Path, Detail string
	Params             map[string]string
}

// noticeKey says whether a status message is worth a notification and identifies it, so
// the same situation in the next pass is not notified again. "" means: no notification.
// Waiting, offline, busy and other passing states are not notified; neither are notes.
func noticeKey(m Msg) string {
	switch m.Code {
	case "conflict_copy_created":
		return "conflict|" + m.Path // path: original
	case "conflict_copy_open":
		return "conflict|" + m.Detail // detail: original
	case "deletion_conflict_open", "file_too_large", "update_blocked", "case_collision":
		return m.Code + "|" + m.Path + "|" + m.Detail
	case "deletions_held", "repo_settings_invalid", "read_only_local_commits", "git_lfs_missing",
		"history_rewritten", "not_on_sync_branch", "folder_missing",
		"forbidden_char", "reserved_name", "trailing_dot_or_space", "path_too_long":
		return m.Code + "|" + m.Path
	}
	return ""
}

// ProblemNotices returns the messages of this pass that need the user and were not there
// in the previous pass, one per situation.
func ProblemNotices(prev, cur []Msg, at time.Time) []Notice {
	before := map[string]bool{}
	for _, m := range prev {
		if k := noticeKey(m); k != "" {
			before[k] = true
		}
	}
	var out []Notice
	seen := map[string]bool{}
	for _, m := range cur {
		k := noticeKey(m)
		if k == "" || before[k] || seen[k] {
			continue
		}
		seen[k] = true
		n := Notice{Time: at, Kind: NoticeProblem, Code: m.Code, Path: m.Path, Detail: m.Detail, Params: m.Params}
		if m.Code == "conflict_copy_open" { // name the original, like conflict_copy_created
			n.Code, n.Path, n.Detail = "conflict_copy_created", m.Detail, m.Path
		}
		out = append(out, n)
	}
	return out
}

// NotifyKinds reads synk.notify: which changes of others are notified. "" or "none":
// none; otherwise a comma-separated list of added, modified, deleted ("all" for all three).
// Renamed files count as modified.
func NotifyKinds(config string) map[string]bool {
	want := map[string]bool{}
	for _, k := range strings.Split(strings.ToLower(config), ",") {
		switch k = strings.TrimSpace(k); k {
		case "all":
			want[ChangeAdded], want[ChangeModified], want[ChangeDeleted] = true, true, true
		case ChangeAdded, ChangeModified, ChangeDeleted:
			want[k] = true
		}
	}
	return want
}

// FormatNotifyKinds is the inverse of NotifyKinds ("none" for none).
func FormatNotifyKinds(want map[string]bool) string {
	var out []string
	for _, k := range []string{ChangeAdded, ChangeModified, ChangeDeleted} {
		if want[k] {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return "none"
	}
	return strings.Join(out, ",")
}

const noticeFiles = 5

// ChangeNotices turns commits that arrived from others into notifications, keeping only
// the kinds of change the user wants. Own commits (same e-mail) and plain merges are skipped.
func ChangeNotices(entries []ActivityEntry, myEmail string, want map[string]bool) []Notice {
	var out []Notice
	for _, e := range entries {
		if e.Merge && e.Kind != KindConflict || strings.EqualFold(e.Email, myEmail) && myEmail != "" {
			continue
		}
		n := Notice{Time: e.Time, Kind: NoticeChanges, Author: e.Author, Commit: e.Commit}
		for _, f := range e.Files {
			change := f.Change
			if change == ChangeRenamed {
				change = ChangeModified
			}
			if !want[change] {
				continue
			}
			switch change {
			case ChangeAdded:
				n.Added++
			case ChangeModified:
				n.Modified++
			case ChangeDeleted:
				n.Deleted++
			}
			if len(n.Files) < noticeFiles {
				n.Files = append(n.Files, f)
			}
		}
		// Files beyond the ones git listed (FilesTotal) are counted as their kind is unknown.
		n.FilesTotal = n.Added + n.Modified + n.Deleted
		if n.FilesTotal == 0 {
			continue
		}
		out = append(out, n)
	}
	return out
}

// Notification storage limits: older or surplus entries are dropped.
const (
	NoticeMaxAge   = 60 * 24 * time.Hour
	NoticeMaxCount = 500
)

// PruneNotices sorts newest first and drops old and surplus notifications.
func PruneNotices(list []Notice, now time.Time) []Notice {
	sort.SliceStable(list, func(i, j int) bool { return list[i].Time.After(list[j].Time) })
	out := list[:0]
	for _, n := range list {
		if now.Sub(n.Time) <= NoticeMaxAge && len(out) < NoticeMaxCount {
			out = append(out, n)
		}
	}
	return out
}

// Resolved reports whether the problem of a notification is gone: its situation is not
// among the messages of the last complete pass. Changes of others are never "resolved".
func Resolved(n Notice, current []Msg) bool {
	if n.Kind != NoticeProblem {
		return false
	}
	k := noticeKey(Msg{Code: n.Code, Path: n.Path, Detail: n.Detail})
	if k == "" {
		return false
	}
	for _, m := range current {
		if noticeKey(m) == k {
			return false
		}
	}
	return true
}
