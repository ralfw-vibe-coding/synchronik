package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"synchronik/internal/plan"
	"synchronik/internal/state"
	"synchronik/internal/testenv"
)

func versions(t *testing.T, w *world, c *testenv.Clone, p string) []plan.Version {
	t.Helper()
	vs, err := w.eng.Versions(context.Background(), c.Dir, p)
	if err != nil {
		t.Fatal(err)
	}
	return vs
}

// countsMatch checks that Files counts as many versions per file as Versions lists.
func countsMatch(t *testing.T, w *world, c *testenv.Clone) {
	t.Helper()
	l, err := w.eng.Files(context.Background(), c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	paths := append([]string{}, l.Files...)
	for _, d := range l.Deleted {
		paths = append(paths, d.Path)
	}
	for _, p := range paths {
		if n := len(versions(t, w, c, p)); l.Counts[p] != n {
			t.Errorf("%s: counted %d versions, listed %d", p, l.Counts[p], n)
		}
	}
}

// Three versions of a file; Bernd brings the first one back. It is a new commit (nothing
// is rewritten) and arrives at Anna like any change.
func TestVersions_ListAndRestore(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	for _, v := range []string{"v1\n", "v2\n", "v3\n"} {
		a.Write("Angebot.txt", v)
		w.sync(a, state.Synced)
	}
	w.sync(b, state.Synced)

	vs := versions(t, w, b, "Angebot.txt")
	if len(vs) != 3 || !vs[0].Current || vs[0].Author != "anna" || vs[2].Change != plan.ChangeAdded {
		t.Fatalf("versions %+v", vs)
	}
	v, err := w.eng.RestoreVersion(context.Background(), b.Dir, "Angebot.txt", vs[2].Commit[:8])
	if err != nil {
		t.Fatal(err)
	}
	if b.Read("Angebot.txt") != "v1\n" || !strings.Contains(lastMessage(b), "synk: restored Angebot.txt") || v.Commit != vs[2].Commit {
		t.Fatalf("content %q, message %q", b.Read("Angebot.txt"), lastMessage(b))
	}
	clean(t, b)
	w.sync(b, state.Synced)
	w.sync(a, state.Synced)
	if a.Read("Angebot.txt") != "v1\n" {
		t.Errorf("anna has %q", a.Read("Angebot.txt"))
	}
	vs = versions(t, w, a, "Angebot.txt")
	if len(vs) != 4 || !vs[0].Current || vs[0].Author != "bernd" {
		t.Errorf("after restoring %+v", vs)
	}
	countsMatch(t, w, a)
	// Restoring the current version changes nothing.
	before := b.Head()
	if _, err := w.eng.RestoreVersion(context.Background(), b.Dir, "Angebot.txt", vs[0].Commit); err != nil || b.Head() != before {
		t.Errorf("restoring the current version: %v, new commit %v", err, b.Head() != before)
	}
}

// A deleted file is listed and comes back.
func TestVersions_DeletedFileComesBack(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Ordner/Liste.txt", "wichtig\n", a, b)
	a.Remove("Ordner/Liste.txt")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)
	if b.Exists("Ordner/Liste.txt") {
		t.Fatal("not deleted at bernd")
	}

	l, err := w.eng.Files(context.Background(), b.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Deleted) != 1 || l.Deleted[0].Path != "Ordner/Liste.txt" || l.Deleted[0].Author != "anna" {
		t.Fatalf("deleted %+v", l.Deleted)
	}
	for _, f := range l.Files {
		if f == "Ordner/Liste.txt" {
			t.Error("deleted file listed as current")
		}
	}
	vs := versions(t, w, b, "Ordner/Liste.txt")
	if len(vs) != 2 || vs[0].Change != plan.ChangeDeleted || vs[0].Restorable() || vs[1].Current {
		t.Fatalf("versions %+v", vs)
	}
	if _, err := w.eng.RestoreVersion(context.Background(), b.Dir, "Ordner/Liste.txt", vs[1].Commit); err != nil {
		t.Fatal(err)
	}
	w.sync(b, state.Synced)
	w.sync(a, state.Synced)
	if a.Read("Ordner/Liste.txt") != "wichtig\n" {
		t.Errorf("not back at anna: %v", files(a))
	}
	if l, _ := w.eng.Files(context.Background(), a.Dir); len(l.Deleted) != 0 {
		t.Errorf("still listed as deleted: %+v", l.Deleted)
	}
	countsMatch(t, w, a)
}

// Versions follow a rename; an old version comes back under the current name.
func TestVersions_FollowRename(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write("alt.txt", "erste\n")
	w.sync(a, state.Synced)
	a.Write("alt.txt", "zweite\n")
	w.sync(a, state.Synced)
	a.Git("mv", "alt.txt", "neu.txt")
	w.sync(a, state.Synced)

	countsMatch(t, w, a)
	vs := versions(t, w, a, "neu.txt")
	if len(vs) != 3 || vs[0].Change != plan.ChangeRenamed || vs[0].From != "alt.txt" || vs[2].Path != "alt.txt" {
		t.Fatalf("versions %+v", vs)
	}
	if _, err := w.eng.RestoreVersion(context.Background(), a.Dir, "neu.txt", vs[2].Commit); err != nil {
		t.Fatal(err)
	}
	if a.Read("neu.txt") != "erste\n" || a.Exists("alt.txt") {
		t.Errorf("files %v", files(a))
	}
}

// Unsent changes are never overwritten (I2); a new file with a deleted file's name is not
// replaced either.
func TestRestore_KeepsUnsentWork(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write("x.txt", "v1\n")
	w.sync(a, state.Synced)
	a.Write("x.txt", "v2\n")
	w.sync(a, state.Synced)
	vs := versions(t, w, a, "x.txt")

	setQuiet(a, "1h")
	a.Write("x.txt", "noch nicht gesendet\n")
	_, err := w.eng.RestoreVersion(context.Background(), a.Dir, "x.txt", vs[1].Commit)
	if !errors.Is(err, ErrNotCommitted) || a.Read("x.txt") != "noch nicht gesendet\n" {
		t.Fatalf("err %v, content %q", err, a.Read("x.txt"))
	}

	setQuiet(a, "0")
	a.Remove("x.txt")
	w.sync(a, state.Synced)
	setQuiet(a, "1h")
	a.Write("x.txt", "ganz neu\n")
	_, err = w.eng.RestoreVersion(context.Background(), a.Dir, "x.txt", vs[1].Commit)
	if !errors.Is(err, ErrNameTaken) || a.Read("x.txt") != "ganz neu\n" {
		t.Fatalf("err %v, content %q", err, a.Read("x.txt"))
	}
	if _, err := w.eng.RestoreVersion(context.Background(), a.Dir, "../x.txt", vs[1].Commit); err == nil {
		t.Error("path outside the folder accepted")
	}
}

// Looking at an old version writes it elsewhere and leaves the folder alone; LFS files
// are downloaded on the way (partial clone).
func TestVersions_ExportLFSFile(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	v1 := strings.Repeat("\x89PNG eins ", 500)
	a.Write("bild.png", v1)
	w.sync(a, state.Synced)
	a.Write("bild.png", strings.Repeat("\x89PNG zwei ", 500))
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	vs := versions(t, w, b, "bild.png")
	if len(vs) != 2 {
		t.Fatalf("versions %+v", vs)
	}
	out := filepath.Join(t.TempDir(), "ansehen", "bild.png")
	if err := w.eng.ExportVersion(context.Background(), b.Dir, "bild.png", vs[1].Commit, out); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(out)
	if string(got) != v1 {
		t.Fatalf("exported %d bytes, starts %q", len(got), string(got[:min(len(got), 40)]))
	}
	clean(t, b)

	if _, err := w.eng.RestoreVersion(context.Background(), b.Dir, "bild.png", vs[1].Commit); err != nil {
		t.Fatal(err)
	}
	if b.Read("bild.png") != v1 {
		t.Error("restored LFS file has the wrong content")
	}
	if blob := b.Git("cat-file", "-p", "HEAD:bild.png"); !strings.HasPrefix(blob, lfsPointerPrefix) {
		t.Errorf("restored file not stored through LFS: %q", blob[:min(len(blob), 60)])
	}
	clean(t, b)
}
