package plan

import (
	"reflect"
	"strings"
	"testing"

	"synchronik/internal/git"
	"synchronik/internal/names"
)

func TestCountsSubject(t *testing.T) {
	ns := []git.NameStatus{{Status: 'M'}, {Status: 'M'}, {Status: 'M'}, {Status: 'A'}, {Status: 'R'}}
	if got := CountChanges(ns).Subject(); got != "synk: 3 modified, 1 added, 1 renamed" {
		t.Fatalf("got %q", got)
	}
	if got := (Counts{Deleted: 87}).Subject(); got != "synk: 87 deleted" {
		t.Fatalf("got %q", got)
	}
}

func TestCommitMessage(t *testing.T) {
	msg := CommitMessage("synk: merge with 2 conflicted copies", KindConflict, "annas-macbook", "0.1.0", "Synk-Conflicts: 2")
	want := "synk: merge with 2 conflicted copies\n\nSynk-Kind: conflict\nSynk-Conflicts: 2\nSynk-Host: annas-macbook\nSynk-Version: 0.1.0\n"
	if msg != want {
		t.Fatalf("got\n%s", msg)
	}
}

func TestDecideIntegration(t *testing.T) {
	cases := []struct {
		name string
		r    Relation
		want Action
	}{
		{"empty everywhere", Relation{LocalUnborn: true}, ActNothing},
		{"first push", Relation{}, ActPush},
		{"fresh clone of filled remote", Relation{LocalUnborn: true, RemoteExists: true}, ActFastForward},
		{"in sync", Relation{RemoteExists: true, Same: true, HadOldRemote: true, OldRemoteIsAncestor: true}, ActNothing},
		{"behind", Relation{RemoteExists: true, LocalBehind: true, HadOldRemote: true, OldRemoteIsAncestor: true}, ActFastForward},
		{"ahead", Relation{RemoteExists: true, LocalAhead: true, HadOldRemote: true, OldRemoteIsAncestor: true}, ActPush},
		{"diverged", Relation{RemoteExists: true, HadOldRemote: true, OldRemoteIsAncestor: true}, ActMerge},
		{"rewritten", Relation{RemoteExists: true, LocalBehind: true, HadOldRemote: true}, ActHalt},
		{"remote branch deleted", Relation{HadOldRemote: true}, ActHalt},
	}
	for _, c := range cases {
		if got := DecideIntegration(c.r); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func st(x, y byte, p string) git.StatusEntry { return git.StatusEntry{X: x, Y: y, Path: p} }

func TestSelectStageable(t *testing.T) {
	changes := []git.StatusEntry{
		st(' ', 'M', "ok.txt"),
		st('?', '?', "Angebot: Müller.docx"),
		st('?', '?', "angebot.docx"), // collides with tracked Angebot.docx
		st(' ', 'D', "CON.txt"),      // deleting a bad name is fine
		st('?', '?', "neu/datei.md"),
	}
	tracked := []string{"ok.txt", "Angebot.docx", "CON.txt"}
	sel := SelectStageable(changes, tracked, 20)

	if want := []string{"CON.txt", "neu/datei.md", "ok.txt"}; !reflect.DeepEqual(sel.Stage, want) {
		t.Errorf("stage = %v, want %v", sel.Stage, want)
	}
	var got []string
	for _, p := range sel.Problems {
		got = append(got, p.Path+"|"+p.Code)
	}
	want := []string{"Angebot: Müller.docx|" + names.ForbiddenChar, "angebot.docx|" + names.CaseCollision}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
}

func TestSelectStageable_DirectoryCollisionHoldsBackFiles(t *testing.T) {
	changes := []git.StatusEntry{st('?', '?', "projekte/neu.txt"), st('?', '?', "andere.txt")}
	tracked := []string{"Projekte/alt.txt"}
	sel := SelectStageable(changes, tracked, 20)
	if !reflect.DeepEqual(sel.Stage, []string{"andere.txt"}) {
		t.Errorf("stage = %v", sel.Stage)
	}
	if len(sel.Problems) == 0 || !strings.Contains(sel.Problems[0].Path, "projekte") {
		t.Errorf("problems = %v", sel.Problems)
	}
}

func TestSelectStageable_TrackedDirectoryKeepsName(t *testing.T) {
	changes := []git.StatusEntry{st('?', '?', "Projekte/neu.txt")}
	tracked := []string{"projekte/alt.txt"}
	sel := SelectStageable(changes, tracked, 20)
	if len(sel.Stage) != 0 {
		t.Errorf("stage = %v, want nothing", sel.Stage)
	}
	if len(sel.Problems) != 1 || sel.Problems[0].Path != "Projekte" || sel.Problems[0].Detail != "projekte" {
		t.Errorf("problems = %v", sel.Problems)
	}
}

func TestDeleteThreshold(t *testing.T) {
	for in, want := range map[string]int{"": 50, "abc": 50, "10": 10, "0": 0} {
		if got := DeleteThreshold(in); got != want {
			t.Errorf("DeleteThreshold(%q) = %d, want %d", in, got, want)
		}
	}
	if HoldDeletions(49, 50) || !HoldDeletions(50, 50) || HoldDeletions(1000, 0) {
		t.Error("HoldDeletions")
	}
}
