package engine

import (
	"context"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"

	"synchronik/internal/state"
	"synchronik/internal/testenv"
)

// files lists the tracked files of a clone, without the .gitattributes synk sets up.
func files(c *testenv.Clone) []string {
	out := strings.TrimSpace(tracked(c))
	if out == "" {
		return nil
	}
	f := strings.Split(out, "\n")
	sort.Strings(f)
	return f
}

// tracked is "git ls-files" without the .gitattributes synk sets up.
func tracked(c *testenv.Clone) string {
	return strings.Replace(c.Git("ls-files"), ".gitattributes\n", "", 1)
}

// copiesOf returns the conflicted copies of orig ("abc.txt" → "abc (conflict … user).txt").
func copiesOf(c *testenv.Clone, orig string) []string {
	stem, ext, _ := strings.Cut(orig, ".")
	re := regexp.MustCompile(`^` + regexp.QuoteMeta(stem) + ` \(conflict \d{4}-\d\d-\d\d \d\d-\d\d-\d\d [^)]+\)` + regexp.QuoteMeta("."+ext) + `$`)
	var out []string
	for _, f := range files(c) {
		if re.MatchString(f) {
			out = append(out, f)
		}
	}
	return out
}

// shared creates a file at anna, syncs it to everyone.
func (w *world) shared(rel, content string, cs ...*testenv.Clone) {
	w.t.Helper()
	cs[0].Write(rel, content)
	for _, c := range cs {
		w.sync(c, state.Synced)
	}
}

func (w *world) converge(cs ...*testenv.Clone) {
	w.t.Helper()
	for _, c := range cs {
		w.eng.Sync(context.Background(), c.Dir)
	}
	head := cs[0].Head()
	for _, c := range cs[1:] {
		if c.Head() != head {
			w.t.Fatalf("%s and %s did not converge", cs[0].User, c.User)
		}
	}
}

// A3: different places of the same text file are merged cleanly.
func TestA3_DifferentPlacesSameTextFile(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("notiz.md", "Titel\n\nAbsatz eins\n\nMitte\n\nAbsatz zwei\n", a, b)

	a.Write("notiz.md", "Titel von Anna\n\nAbsatz eins\n\nMitte\n\nAbsatz zwei\n")
	b.Write("notiz.md", "Titel\n\nAbsatz eins\n\nMitte\n\nAbsatz zwei von Bernd\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)
	w.converge(a, b)

	want := "Titel von Anna\n\nAbsatz eins\n\nMitte\n\nAbsatz zwei von Bernd\n"
	if got := a.Read("notiz.md"); got != want {
		t.Errorf("merged content %q", got)
	}
	if len(files(a)) != 1 {
		t.Errorf("unexpected files %v", files(a))
	}
}

// A4: the same place of a text file: the version first on the server keeps the name,
// the other becomes a conflicted copy, reported in the status.
func TestA4_SamePlaceGivesConflictCopy(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Angebot.txt", "Preis: 100\n", a, b)

	a.Write("Angebot.txt", "Preis: 120\n")
	b.Write("Angebot.txt", "Preis: 90\n")
	w.sync(a, state.Synced)
	r := w.sync(b, state.Conflict)

	cp := copiesOf(b, "Angebot.txt")
	if len(cp) != 1 || !strings.Contains(cp[0], " bernd)") {
		t.Fatalf("copies: %v (files %v)", cp, files(b))
	}
	if b.Read("Angebot.txt") != "Preis: 120\n" || b.Read(cp[0]) != "Preis: 90\n" {
		t.Errorf("original %q, copy %q", b.Read("Angebot.txt"), b.Read(cp[0]))
	}
	if !hasMessage(r, MsgConflictCopyCreated, "Angebot.txt") {
		t.Errorf("messages %+v", r.Messages)
	}
	if msg := lastMessage(b); !strings.HasPrefix(msg, "synk: merge, 1 conflict copy\n") ||
		!strings.Contains(msg, "Synk-Kind: conflict") || !strings.Contains(msg, "Synk-Conflicts: 1") {
		t.Errorf("commit message:\n%s", msg)
	}
	for _, f := range files(b) {
		if strings.Contains(b.Read(f), "<<<<<<<") {
			t.Errorf("conflict markers in %s (I4)", f)
		}
	}

	// Anna gets the copy too; the status stays "conflict" until someone deletes it.
	r = w.sync(a, state.Conflict)
	if !hasMessage(r, MsgConflictCopyOpen, cp[0]) || a.Read(cp[0]) != "Preis: 90\n" {
		t.Errorf("anna: messages %+v", r.Messages)
	}
	head := b.Head()
	w.sync(b, state.Conflict) // idempotent: nothing new
	if b.Head() != head {
		t.Error("idle pass changed something")
	}

	a.Remove(cp[0])
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)
	if b.Exists(cp[0]) {
		t.Error("deleted copy came back")
	}
}

// A4 (binary): same handling for binary files.
func TestA4_BinaryFileConflict(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Bild.png", "\x89PNG\x00\x01original", a, b)
	a.Write("Bild.png", "\x89PNG\x00\x01anna")
	b.Write("Bild.png", "\x89PNG\x00\x01bernd")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)
	cp := copiesOf(b, "Bild.png")
	if len(cp) != 1 || b.Read("Bild.png") != "\x89PNG\x00\x01anna" || b.Read(cp[0]) != "\x89PNG\x00\x01bernd" {
		t.Errorf("copies %v", cp)
	}
}

// A16: three people change the same file: first keeps the name, two copies.
func TestA16_ThreeVersions(t *testing.T) {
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

	cp := copiesOf(a, "plan.txt")
	if len(cp) != 2 || a.Read("plan.txt") != "anna\n" {
		t.Fatalf("copies %v, original %q", cp, a.Read("plan.txt"))
	}
	got := map[string]bool{a.Read(cp[0]): true, a.Read(cp[1]): true}
	if !got["bernd\n"] || !got["carla\n"] {
		t.Errorf("copy contents %v", got)
	}
}

// A17: A changes a file, B deletes it: the change wins, in both orders, and the deletion
// becomes a decision for the one who merges.
func TestA17_ModifyBeatsDelete(t *testing.T) {
	for _, deleterFirst := range []bool{false, true} {
		w := newWorld(t)
		a, b := w.add("anna"), w.add("bernd")
		w.shared("bericht.txt", "v1\n", a, b)
		a.Write("bericht.txt", "v2 von Anna\n")
		b.Remove("bericht.txt")
		first, second := a, b
		if deleterFirst {
			first, second = b, a
		}
		w.sync(first, state.Synced)
		r := w.sync(second, state.Conflict) // the change won; the user still decides about the deletion
		if !hasMessage(r, MsgModifiedFileKept, "bericht.txt") || !hasMessage(r, MsgDeletionConflict, "bericht.txt") {
			t.Errorf("deleterFirst=%v: messages %+v", deleterFirst, r.Messages)
		}
		w.converge(a, b)
		for _, c := range []*testenv.Clone{a, b} {
			if !c.Exists("bericht.txt") || c.Read("bericht.txt") != "v2 von Anna\n" {
				t.Errorf("deleterFirst=%v: %s lost the change", deleterFirst, c.User)
			}
		}
	}
}

// A18: Angebot.docx and angebot.docx created at the same time: one keeps the name, one copy.
func TestA18_SameNameDifferentCase(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("needs a case-insensitive file system to be meaningful")
	}
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("start.txt", "x\n", a, b)
	a.Write("Angebot.docx", "anna")
	b.Write("angebot.docx", "bernd")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)
	w.converge(a, b)
	got := files(a)
	if len(got) != 3 || got[0] != "Angebot.docx" || !strings.HasPrefix(got[1], "angebot (conflict ") {
		t.Fatalf("files %v", got)
	}
	if a.Read("Angebot.docx") != "anna" || a.Read(got[1]) != "bernd" {
		t.Error("wrong contents")
	}
	if st := b.Git("status", "--porcelain"); st != "" {
		t.Errorf("bernd's work tree is not clean:\n%s", st)
	}
}

// Both create a new file with the same name: like a concurrent change.
func TestConflict_SameNewFile(t *testing.T) {
	w := newEmptyWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("todo.txt", "anna\n")
	b.Write("todo.txt", "bernd\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict) // also covers the first sync on an unborn branch
	if cp := copiesOf(b, "todo.txt"); len(cp) != 1 || b.Read(cp[0]) != "bernd\n" || b.Read("todo.txt") != "anna\n" {
		t.Errorf("files %v", files(b))
	}
}

// File against folder of the same name: the folder stays, the file becomes a copy.
func TestConflict_FileAgainstFolder(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("start.txt", "x\n", a, b)
	a.Write("Archiv/alt.txt", "im Ordner\n")
	b.Write("Archiv", "eine Datei\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)
	w.converge(a, b)
	if a.Read("Archiv/alt.txt") != "im Ordner\n" {
		t.Error("folder lost")
	}
	var cp []string
	for _, f := range files(a) {
		if strings.HasPrefix(f, "Archiv (conflict ") {
			cp = append(cp, f)
		}
	}
	if len(cp) != 1 || a.Read(cp[0]) != "eine Datei\n" {
		t.Errorf("files %v", files(a))
	}
}

// Repeated conflicts by the same person in the same second get unique names.
func TestConflict_UniqueNames(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("x.txt", "0\n", a, b)

	// Bernd's commits all carry the same time.
	fixed := w.eng
	fixed.Git.Env = append(append([]string{}, w.eng.Git.Env...),
		"GIT_COMMITTER_DATE=2026-12-24T12:00:00", "GIT_AUTHOR_DATE=2026-12-24T12:00:00")
	for round, want := range []string{state.Synced, state.Conflict} {
		a.Write("x.txt", "anna "+string(rune('1'+round))+"\n")
		b.Write("x.txt", "bernd "+string(rune('1'+round))+"\n")
		w.sync(a, want)
		if r := fixed.Sync(context.Background(), b.Dir); r.Status != state.Conflict {
			t.Fatalf("round %d: bernd %q %+v", round, r.Status, r.Messages)
		}
	}
	w.converge(a, b)
	cp := copiesOf(a, "x.txt")
	if len(cp) != 2 || cp[0] != "x (conflict 2026-12-24 12-00-00 bernd 2).txt" || cp[1] != "x (conflict 2026-12-24 12-00-00 bernd).txt" {
		t.Fatalf("copies %v", cp)
	}
}
