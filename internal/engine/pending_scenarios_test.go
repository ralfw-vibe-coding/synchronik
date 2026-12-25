package engine

import (
	"context"
	"os"
	"testing"

	"synchronik/internal/state"
)

func pendingStates(t *testing.T, w *world, dir string) map[string]PendingFile {
	t.Helper()
	list, err := w.eng.Pending(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]PendingFile{}
	for _, f := range list {
		m[f.Path] = f
	}
	return m
}

// 8b: synk pending shows what waits; synk push sends single files or everything now.
func TestPushSendsNowWithoutQuietTime(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	setQuiet(a, "1h")
	a.Write("Bericht.docx", "fertig")
	a.Write("Entwurf/notiz.md", "noch dran")
	w.sync(a, state.Pending)

	p := pendingStates(t, w, a.Dir)
	if p["Bericht.docx"].State != PendingWaiting || p["Bericht.docx"].ReadyAt.IsZero() || p["Entwurf/notiz.md"].State != PendingWaiting {
		t.Fatalf("pending %+v", p)
	}

	r := w.eng.Push(context.Background(), a.Dir, []string{"Bericht.docx"})
	if r.Status != state.Pending {
		t.Fatalf("push one file: %q %+v", r.Status, r.Messages)
	}
	w.sync(b, state.Synced)
	if !b.Exists("Bericht.docx") || b.Exists("Entwurf/notiz.md") {
		t.Fatalf("bernd has %v", files(b))
	}
	p = pendingStates(t, w, a.Dir)
	if len(p) != 1 || p["Entwurf/notiz.md"].State != PendingWaiting {
		t.Errorf("pending after pushing one file: %+v", p)
	}

	if r := w.eng.Push(context.Background(), a.Dir, []string{"Entwurf"}); r.Status != state.Synced {
		t.Fatalf("push folder: %q %+v", r.Status, r.Messages)
	}
	if p := pendingStates(t, w, a.Dir); len(p) != 0 {
		t.Errorf("still pending: %+v", p)
	}
}

// Pending also lists committed but unpushed changes, held deletions and blocked files.
func TestPendingListsUnpushedHeldBlocked(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		a.Write(f, f)
	}
	w.sync(a, state.Synced)
	a.Git("config", "synk.deleteThreshold", "2")
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		a.Remove(f)
	}
	a.Write("Mai:Juni.txt", "x") // forbidden on Windows
	w.sync(a, state.Problem)

	// Offline: a commit stays local.
	remote := a.Git("config", "remote.origin.url")
	a.Git("config", "remote.origin.url", w.env.Root+"/nowhere.git")
	a.Write("neu.txt", "neu")
	w.sync(a, state.Offline)
	p := pendingStates(t, w, a.Dir)
	want := map[string]string{"a.txt": PendingHeld, "b.txt": PendingHeld, "c.txt": PendingHeld,
		"Mai:Juni.txt": PendingBlocked, "neu.txt": PendingUnpushed}
	for path, st := range want {
		if p[path].State != st {
			t.Errorf("%s: %q, want %q (all: %+v)", path, p[path].State, st, p)
		}
	}
	if len(p) != len(want) {
		t.Errorf("pending %+v", p)
	}
	a.Git("config", "remote.origin.url", remote[:len(remote)-1])
	_ = os.Remove
}
