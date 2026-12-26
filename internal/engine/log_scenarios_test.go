package engine

import (
	"context"
	"testing"

	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// Activity: who changed which files, newest first, without plain merges; local commits
// that are not on the server yet are marked.
func TestLog_ShowsWhoChangedWhat(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")

	a.Write("Angebot.txt", "Preis: 100\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)
	b.Write("Angebot.txt", "Preis: 120\n")
	b.Write("Notizen.txt", "Anruf\n")
	w.sync(b, state.Synced)
	a.Write("Kunden/Liste.txt", "Müller\n") // concurrent: anna merges bernd's commit
	w.sync(a, state.Synced)
	a.Git("mv", "Notizen.txt", "Kunden/Notizen.txt")
	a.CommitAll("Move notes") // another tool's commit, not pushed yet

	got, err := w.eng.Log(context.Background(), a.Dir, LogOptions{})
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		author, kind string
		pushed       bool
		files        []plan.ActivityFile
	}
	want := []row{
		{"anna", "", false, []plan.ActivityFile{{Change: plan.ChangeRenamed, From: "Notizen.txt", Path: "Kunden/Notizen.txt"}}},
		{"anna", plan.KindChanges, true, []plan.ActivityFile{{Change: plan.ChangeAdded, Path: "Kunden/Liste.txt"}}},
		{"bernd", plan.KindChanges, true, []plan.ActivityFile{{Change: plan.ChangeModified, Path: "Angebot.txt"}, {Change: plan.ChangeAdded, Path: "Notizen.txt"}}},
		{"anna", plan.KindChanges, true, []plan.ActivityFile{{Change: plan.ChangeAdded, Path: "Angebot.txt"}}},
	}
	if len(got) < len(want) {
		t.Fatalf("got %d entries: %+v", len(got), got)
	}
	for i, wr := range want {
		g := got[i]
		if g.Author != wr.author || g.Kind != wr.kind || g.Pushed != wr.pushed || g.Repo != a.Dir || g.Merge {
			t.Errorf("entry %d: %s %q pushed=%v merge=%v, want %s %q pushed=%v", i, g.Author, g.Kind, g.Pushed, g.Merge, wr.author, wr.kind, wr.pushed)
		}
		if len(g.Files) != len(wr.files) {
			t.Errorf("entry %d files %+v, want %+v", i, g.Files, wr.files)
			continue
		}
		for j := range wr.files {
			if g.Files[j] != wr.files[j] {
				t.Errorf("entry %d file %d: %+v, want %+v", i, j, g.Files[j], wr.files[j])
			}
		}
	}
	if lim, _ := w.eng.Log(context.Background(), a.Dir, LogOptions{Limit: 2}); len(lim) != 2 {
		t.Errorf("limit 2: %d entries", len(lim))
	}
}

// The activity of a partial clone needs no file contents from the server.
func TestLog_WorksOfflineInPartialClone(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write("Bericht.txt", "Fassung 1\n")
	w.sync(a, state.Synced)
	a.Git("mv", "Bericht.txt", "Bericht 2026.txt") // staged by another tool (F28)
	w.sync(a, state.Synced)
	a.Write("Bericht 2026.txt", "Fassung 2\n")
	w.sync(a, state.Synced)

	c := w.add("carl") // partial clone: old file versions stay on the server
	c.Git("remote", "set-url", "origin", w.env.Root+"/nowhere.git")
	got, err := w.eng.Log(context.Background(), c.Dir, LogOptions{})
	if err != nil {
		t.Fatalf("log needs the server: %v", err)
	}
	if len(got) < 2 || got[0].FilesTotal == 0 {
		t.Errorf("entries %+v", got)
	}
}

func TestLog_EmptyRepository(t *testing.T) {
	w := newEmptyWorld(t)
	a := w.env.Clone("anna") // plain clone of the empty server, no commit yet
	got, err := w.eng.Log(context.Background(), a.Dir, LogOptions{})
	if err != nil || len(got) != 0 {
		t.Errorf("got %+v, %v", got, err)
	}
}

// A merge that created a conflicted copy appears in the activity, with the count.
func TestLog_ShowsConflicts(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Angebot.txt", "Preis: 100\n", a, b)
	a.Write("Angebot.txt", "Preis: 120\n")
	b.Write("Angebot.txt", "Preis: 90\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)

	got, err := w.eng.Log(context.Background(), b.Dir, LogOptions{Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Kind != plan.KindConflict || got[0].Conflicts != 1 || got[0].Author != "bernd" {
		t.Errorf("newest entry %+v", got)
	}
}
