package plan

import (
	"strings"
	"testing"
	"time"
)

// record builds one commit as git log -z --name-status --format=ActivityLogFormat prints it.
func record(hash, parents, name, email, date, subject, kind, host, conflicts string, files ...string) string {
	head := "\x1e" + strings.Join([]string{hash, parents, name, email, date, subject, kind, host, conflicts}, "\x1f") + "\x1f"
	if len(files) == 0 {
		return head + "\x00\n"
	}
	return head + "\x00\n" + strings.Join(files, "\x00") + "\x00"
}

func TestParseActivity(t *testing.T) {
	out := record("c3", "c2", "Anna", "anna@x", "2026-12-26T10:00:00+01:00", "synk: 1 renamed, 1 modified", "changes", "annas-mac", "",
		"R100", "a b.txt", "neu/c.txt", "M", "ü.txt") +
		record("c2", "c1 b1", "Bernd", "bernd@x", "2026-12-26T09:00:00+01:00", "synk: merge", "merge", "", "") +
		record("c1", "c0 b0", "Bernd", "bernd@x", "2026-12-26T08:00:00+01:00", "synk: merge with 2 conflicted copies", "conflict", "bernds-pc", "2") +
		record("c0", "", "Claude", "claude@x", "2026-12-25T08:00:00Z", "Add notes", "", "", "",
			"A", "notes.md", "D", "old.md", "C75", "x.md", "y.md")
	got := ParseActivity(out)
	if len(got) != 3 {
		t.Fatalf("got %d entries, want 3 (plain merge left out): %+v", len(got), got)
	}
	a := got[0]
	if a.Commit != "c3" || a.Author != "Anna" || a.Kind != KindChanges || a.Host != "annas-mac" || a.Merge {
		t.Errorf("entry 0: %+v", a)
	}
	if !a.Time.Equal(time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("time %v", a.Time)
	}
	want := []ActivityFile{{Change: ChangeRenamed, From: "a b.txt", Path: "neu/c.txt"}, {Change: ChangeModified, Path: "ü.txt"}}
	if a.FilesTotal != 2 || len(a.Files) != 2 || a.Files[0] != want[0] || a.Files[1] != want[1] {
		t.Errorf("files %+v", a.Files)
	}
	c := got[1]
	if c.Kind != KindConflict || !c.Merge || c.Conflicts != 2 || len(c.Files) != 0 {
		t.Errorf("conflict entry %+v", c)
	}
	o := got[2]
	if o.Kind != "" || o.Subject != "Add notes" || o.FilesTotal != 3 ||
		o.Files[0] != (ActivityFile{Change: ChangeAdded, Path: "notes.md"}) ||
		o.Files[1] != (ActivityFile{Change: ChangeDeleted, Path: "old.md"}) ||
		o.Files[2] != (ActivityFile{Change: ChangeAdded, Path: "y.md"}) {
		t.Errorf("other tool's entry %+v", o)
	}
}

func TestParseActivityCapsFiles(t *testing.T) {
	var files []string
	for i := 0; i < MaxActivityFiles+5; i++ {
		files = append(files, "D", "f"+strings.Repeat("x", i%3))
	}
	got := ParseActivity(record("c", "p", "A", "a@x", "2026-12-26T10:00:00Z", "synk: 205 deleted", "deletions", "", "", files...))
	if len(got) != 1 || len(got[0].Files) != MaxActivityFiles || got[0].FilesTotal != MaxActivityFiles+5 {
		t.Fatalf("got %d files, total %d", len(got[0].Files), got[0].FilesTotal)
	}
}

func TestMergeActivity(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 26, h, 0, 0, 0, time.UTC) }
	a := []ActivityEntry{{Commit: "a2", Time: at(12)}, {Commit: "a1", Time: at(9)}}
	b := []ActivityEntry{{Commit: "b1", Time: at(10)}}
	got := MergeActivity([][]ActivityEntry{a, b}, 2)
	if len(got) != 2 || got[0].Commit != "a2" || got[1].Commit != "b1" {
		t.Errorf("got %+v", got)
	}
	if n := len(MergeActivity([][]ActivityEntry{a, b}, 0)); n != 3 {
		t.Errorf("no limit: %d", n)
	}
}
