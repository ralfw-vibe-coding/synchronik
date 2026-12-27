package engine

import (
	"context"
	"testing"

	"synchronik/internal/state"
)

func notifications(t *testing.T, w *world, dir string) []Notification {
	t.Helper()
	list, err := w.eng.Notifications(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func unread(list []Notification) int {
	n := 0
	for _, x := range list {
		if !x.Ignored {
			n++
		}
	}
	return n
}

// A conflict is notified once, not again in every pass while it stays open; changes of
// others only when wanted, and only the wanted kinds.
func TestNotify_ConflictOnceAndChangesOfOthers(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("plan.txt", "v0\n", a, b)
	if n := len(notifications(t, w, b.Dir)); n != 0 {
		t.Fatalf("%d notifications without changes wanted", n)
	}

	a.Write("plan.txt", "anna\n")
	b.Write("plan.txt", "bernd\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)
	w.sync(b, state.Conflict)
	list := notifications(t, w, b.Dir)
	if len(list) != 1 || list[0].Code != "conflict_copy_created" || list[0].Path != "plan.txt" || list[0].Ignored {
		t.Fatalf("notifications %+v", list)
	}

	b.Git("config", "synk.notify", "added,deleted")
	a.Write("neu.txt", "neu\n")
	a.Write("plan.txt", "anna 2\n") // modified: not wanted
	w.sync(a, state.Conflict)       // anna has bernd's copy by now
	w.sync(b, state.Conflict)
	list = notifications(t, w, b.Dir)
	if len(list) != 2 || list[0].Kind != "changes" || list[0].Author != "anna" || list[0].Added != 1 || list[0].Modified != 0 {
		t.Fatalf("notifications %+v", list)
	}
	if unread(list) != 2 {
		t.Fatalf("unread %d", unread(list))
	}

	if n, err := w.eng.Ignore(context.Background(), b.Dir, []string{list[1].ID}); n != 1 || err != nil {
		t.Fatalf("mark one: %d %v", n, err)
	}
	if got := unread(notifications(t, w, b.Dir)); got != 1 {
		t.Fatalf("unread after one: %d", got)
	}
	if n, err := w.eng.Ignore(context.Background(), b.Dir, nil); n != 1 || err != nil {
		t.Fatalf("mark all: %d %v", n, err)
	}
	if got := unread(notifications(t, w, b.Dir)); got != 0 {
		t.Fatalf("unread after all: %d", got)
	}

	// Own changes are never notified.
	b.Write("eigen.txt", "x\n")
	w.sync(b, state.Conflict)
	if got := unread(notifications(t, w, b.Dir)); got != 0 {
		t.Fatalf("own change notified")
	}
}

// A conflict resolved on one computer disappears from the notifications everywhere,
// with the next pass; an ignored one stays listed until it is resolved.
func TestNotify_ResolvedConflictDisappearsEverywhere(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("plan.txt", "v0\n", a, b)
	a.Write("plan.txt", "anna\n")
	b.Write("plan.txt", "bernd\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)
	w.sync(a, state.Conflict) // anna gets the copy, and a notification
	for _, c := range []string{a.Dir, b.Dir} {
		if list := notifications(t, w, c); len(list) != 1 || list[0].Ignored {
			t.Fatalf("%s: %+v", c, list)
		}
	}
	if _, err := w.eng.Ignore(context.Background(), a.Dir, nil); err != nil {
		t.Fatal(err)
	}
	if list := notifications(t, w, a.Dir); len(list) != 1 || !list[0].Ignored {
		t.Fatalf("ignored: %+v", list)
	}

	resolve(t, w, b, "plan.txt", KeepBoth)
	w.sync(b, state.Synced)
	if n := len(notifications(t, w, b.Dir)); n != 0 {
		t.Errorf("bernd still has %d", n)
	}
	w.sync(a, state.Synced)
	if n := len(notifications(t, w, a.Dir)); n != 0 {
		t.Errorf("anna still has %d", n)
	}
}
