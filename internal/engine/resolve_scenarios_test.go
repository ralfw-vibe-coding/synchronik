package engine

import (
	"context"
	"errors"
	"strings"
	"testing"

	"synchronik/internal/state"
	"synchronik/internal/testenv"
)

func conflicts(t *testing.T, w *world, c *testenv.Clone) []Conflict {
	t.Helper()
	list, err := w.eng.ConflictList(context.Background(), c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func resolve(t *testing.T, w *world, c *testenv.Clone, p, keep string) {
	t.Helper()
	if err := w.eng.ResolveConflict(context.Background(), c.Dir, p, keep); err != nil {
		t.Fatalf("resolve %s %s: %v", p, keep, err)
	}
}

// Three versions: the decisions go one at a time, oldest other version first, until one
// accepted version is left. Everyone ends up with the same files.
func TestResolve_ThreeVersionsOneAtATime(t *testing.T) {
	w := newWorld(t)
	a, b, c := w.add("anna"), w.add("bernd"), w.add("carla")
	w.shared("plan.txt", "v0\n", a, b, c)
	a.Write("plan.txt", "anna\n")
	b.Write("plan.txt", "bernd\n")
	c.Write("plan.txt", "carla\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)
	w.sync(c, state.Conflict)
	w.converge(a, b, c)

	list := conflicts(t, w, a)
	if len(list) != 1 || list[0].Kind != ConflictVersions || list[0].Path != "plan.txt" || list[0].More != 1 {
		t.Fatalf("conflicts %+v", list)
	}
	first := list[0].Other
	if first.Author == "" || first.Time.IsZero() || list[0].Accepted.Author != "anna" {
		t.Errorf("versions %+v / %+v", list[0].Accepted, first)
	}
	firstContent := a.Read(first.Path)

	resolve(t, w, a, "plan.txt", KeepOther) // the other version replaces anna's
	if a.Read("plan.txt") != firstContent || a.Exists(first.Path) {
		t.Fatalf("plan.txt %q, copy still there: %v", a.Read("plan.txt"), a.Exists(first.Path))
	}
	list = conflicts(t, w, a)
	if len(list) != 1 || list[0].More != 0 {
		t.Fatalf("second decision %+v", list)
	}
	second := list[0].Other.Path

	resolve(t, w, a, "plan.txt", KeepBoth) // the last copy stays, under a normal name
	if len(conflicts(t, w, a)) != 0 {
		t.Fatal("conflict still open")
	}
	kept := strings.Replace(second, "(conflict ", "(version ", 1)
	if !a.Exists(kept) || a.Exists(second) {
		t.Fatalf("files %v", files(a))
	}
	w.sync(a, state.Synced)
	w.converge(a, b, c)
	for _, x := range []*testenv.Clone{b, c} {
		if x.Read("plan.txt") != firstContent || !x.Exists(kept) || len(copiesOf(x, "plan.txt")) != 0 {
			t.Errorf("%s: files %v", x.User, files(x))
		}
	}
}

// Keeping the accepted version removes the copy, for everyone.
func TestResolve_KeepAccepted(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("plan.txt", "v0\n", a, b)
	a.Write("plan.txt", "anna\n")
	b.Write("plan.txt", "bernd\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)

	resolve(t, w, b, "plan.txt", KeepAccepted)
	w.sync(b, state.Synced)
	w.sync(a, state.Synced)
	if len(copiesOf(a, "plan.txt")) != 0 || a.Read("plan.txt") != "anna\n" {
		t.Errorf("anna: files %v", files(a))
	}
}

// A version changed after the last pass is not thrown away (I2).
func TestResolve_ChangedVersionIsNotDiscarded(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("plan.txt", "v0\n", a, b)
	a.Write("plan.txt", "anna\n")
	b.Write("plan.txt", "bernd\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)

	cp := copiesOf(b, "plan.txt")[0]
	b.Write(cp, "bernd, weiter bearbeitet\n")
	err := w.eng.ResolveConflict(context.Background(), b.Dir, "plan.txt", KeepAccepted)
	if !errors.Is(err, ErrChangedMeanwhile) || b.Read(cp) != "bernd, weiter bearbeitet\n" {
		t.Fatalf("err %v, copy %q", err, b.Read(cp))
	}
}

// Changed against deleted: the change wins first, then the user decides (A17).
func TestResolve_DeletedAgainstChanged(t *testing.T) {
	for _, keep := range []string{KeepAccepted, KeepOther} {
		w := newWorld(t)
		a, b := w.add("anna"), w.add("bernd")
		w.shared("bericht.txt", "v1\n", a, b)
		b.Remove("bericht.txt")
		w.sync(b, state.Synced)
		a.Write("bericht.txt", "v2 von Anna\n")
		r := w.sync(a, state.Conflict)
		if !hasMessage(r, MsgDeletionConflict, "bericht.txt") {
			t.Fatalf("messages %+v", r.Messages)
		}
		list := conflicts(t, w, a)
		if len(list) != 1 || list[0].Kind != ConflictDeleted || list[0].Other.Author != "bernd" || !list[0].Other.Deleted {
			t.Fatalf("conflicts %+v", list)
		}

		resolve(t, w, a, "bericht.txt", keep)
		w.sync(a, state.Synced)
		w.converge(a, b)
		want := keep == KeepAccepted
		for _, x := range []*testenv.Clone{a, b} {
			if x.Exists("bericht.txt") != want {
				t.Errorf("keep=%s: %s has bericht.txt: %v", keep, x.User, x.Exists("bericht.txt"))
			}
		}
	}
}
