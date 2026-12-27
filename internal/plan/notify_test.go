package plan

import (
	"testing"
	"time"
)

func TestProblemNoticesOnlyNewSituations(t *testing.T) {
	prev := []Msg{{Code: "conflict_copy_open", Path: "a (conflict 2026-12-24 10-00-00 x).txt", Detail: "a.txt"}, {Code: "waiting_for_quiet_time", Detail: "2"}}
	cur := []Msg{
		{Code: "conflict_copy_open", Path: "a (conflict 2026-12-24 10-00-00 x).txt", Detail: "a.txt"}, // still open
		{Code: "conflict_copy_created", Path: "b.txt", Detail: "b (conflict 2026-12-24 11-00-00 x).txt"},
		{Code: "conflict_copy_open", Path: "b (conflict 2026-12-24 11-00-00 y).txt", Detail: "b.txt"}, // same file
		{Code: "deletions_held", Detail: "80"},
		{Code: "waiting_for_quiet_time", Detail: "3"},
		{Code: "server_unreachable"},
	}
	got := ProblemNotices(prev, cur, time.Now())
	if len(got) != 2 || got[0].Path != "b.txt" || got[1].Code != "deletions_held" {
		t.Fatalf("got %+v", got)
	}
}

func TestNotifyKinds(t *testing.T) {
	for in, want := range map[string]string{"": "none", "none": "none", "all": "added,modified,deleted", "deleted, added": "added,deleted", "x": "none"} {
		if got := FormatNotifyKinds(NotifyKinds(in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestChangeNotices(t *testing.T) {
	entries := []ActivityEntry{
		{Commit: "1", Author: "Balin", Email: "balin@x", Files: []ActivityFile{{Change: "added", Path: "a"}, {Change: "deleted", Path: "b"}, {Change: "renamed", Path: "c", From: "d"}}},
		{Commit: "2", Author: "Ich", Email: "me@x", Files: []ActivityFile{{Change: "added", Path: "e"}}},
		{Commit: "3", Author: "Balin", Email: "balin@x", Merge: true},
		{Commit: "4", Author: "Balin", Email: "balin@x", Files: []ActivityFile{{Change: "deleted", Path: "f"}}},
	}
	got := ChangeNotices(entries, "ME@x", NotifyKinds("added,modified"))
	if len(got) != 1 || got[0].Commit != "1" || got[0].Added != 1 || got[0].Modified != 1 || got[0].Deleted != 0 || got[0].FilesTotal != 2 {
		t.Fatalf("got %+v", got)
	}
}
