package engine

import (
	"encoding/binary"
	"encoding/hex"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"synchronik/internal/plan"
	"synchronik/internal/state"
	"synchronik/internal/testenv"
)

// opened simulates that a program (like GridCraft) opened the file at t: macOS records
// that in com.apple.lastuseddate#PS.
func opened(t *testing.T, c *testenv.Clone, rel string, at time.Time) {
	t.Helper()
	b := make([]byte, 16)
	binary.LittleEndian.PutUint64(b[0:8], uint64(at.Unix()))
	binary.LittleEndian.PutUint64(b[8:16], uint64(at.Nanosecond()))
	if out, err := exec.Command("/usr/bin/xattr", "-wx", "com.apple.lastuseddate#PS", hex.EncodeToString(b), c.Path(rel)).CombinedOutput(); err != nil {
		t.Fatalf("xattr: %v %s", err, out)
	}
}

func needMac(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("last-opened time is only known on macOS so far")
	}
}

// GridCraft case: Bernd has the old version open (no lock, no handle), Anna's version
// arrives, Bernd saves: his save becomes a conflicted copy, Anna's version stays.
func TestStaleSave_BinaryBecomesConflictCopy(t *testing.T) {
	needMac(t)
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Liste.xlsx", "v1", a, b)
	opened(t, b, "Liste.xlsx", time.Now().Add(-10*time.Minute))

	a.Write("Liste.xlsx", "v2 anna")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced) // Anna's version arrives while GridCraft holds v1 in memory
	if b.Read("Liste.xlsx") != "v2 anna" {
		t.Fatal("update did not arrive")
	}

	b.Write("Liste.xlsx", "v1 + bernd") // GridCraft saves its old state
	r := w.sync(b, state.Conflict)
	cp := copiesOf(b, "Liste.xlsx")
	if !hasMessage(r, MsgConflictCopyCreated, "Liste.xlsx") || len(cp) != 1 {
		t.Fatalf("messages %+v, files %v", r.Messages, files(b))
	}
	checkCause(t, r, "Liste.xlsx", plan.CauseStaleSave, "anna")
	if b.Read("Liste.xlsx") != "v2 anna" || b.Read(cp[0]) != "v1 + bernd" {
		t.Errorf("original %q, copy %q", b.Read("Liste.xlsx"), b.Read(cp[0]))
	}
	w.converge(a, b)
	if a.Read("Liste.xlsx") != "v2 anna" || len(copiesOf(a, "Liste.xlsx")) != 1 {
		t.Error("anna's version must survive, with bernd's copy next to it")
	}
}

// Text files are merged: both changes survive, no copy.
func TestStaleSave_TextIsMerged(t *testing.T) {
	needMac(t)
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	base := "Titel\n\nAbsatz A\n\nMitte\n\nAbsatz B\n"
	w.shared("notiz.md", base, a, b)
	opened(t, b, "notiz.md", time.Now().Add(-10*time.Minute))

	a.Write("notiz.md", strings.Replace(base, "Titel", "Titel von Anna", 1))
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	b.Write("notiz.md", strings.Replace(base, "Absatz B", "Absatz B von Bernd", 1)) // based on the old text
	r := w.sync(b, state.Pending)
	if !hasMessage(r, MsgStaleSaveMerged, "notiz.md") {
		t.Fatalf("messages %+v", r.Messages)
	}
	want := "Titel von Anna\n\nAbsatz A\n\nMitte\n\nAbsatz B von Bernd\n"
	if b.Read("notiz.md") != want {
		t.Fatalf("merged %q", b.Read("notiz.md"))
	}
	w.sync(b, state.Synced) // the merge result is committed like a normal change
	w.sync(a, state.Synced)
	if a.Read("notiz.md") != want || len(copiesOf(a, "notiz.md")) != 0 {
		t.Errorf("anna has %q", a.Read("notiz.md"))
	}

	// GridCraft still holds the old text and saves again: merged again, nothing lost.
	b.Write("notiz.md", strings.Replace(strings.Replace(base, "Absatz B", "Absatz B von Bernd", 1), "Absatz A", "Absatz A auch", 1))
	w.sync(b, state.Pending)
	w.sync(b, state.Synced)
	if got := b.Read("notiz.md"); got != "Titel von Anna\n\nAbsatz A auch\n\nMitte\n\nAbsatz B von Bernd\n" {
		t.Errorf("second save: %q", got)
	}
}

// Overlapping text changes: the stale save becomes a conflicted copy.
func TestStaleSave_TextOverlapGivesCopy(t *testing.T) {
	needMac(t)
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("x.txt", "eins\n", a, b)
	opened(t, b, "x.txt", time.Now().Add(-10*time.Minute))
	a.Write("x.txt", "eins von Anna\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)
	b.Write("x.txt", "eins von Bernd\n")
	w.sync(b, state.Conflict)
	if b.Read("x.txt") != "eins von Anna\n" || len(copiesOf(b, "x.txt")) != 1 {
		t.Errorf("files %v", files(b))
	}
}

// Bernd opened the new version before saving: a normal change, his save wins.
func TestStaleSave_ReopenedIsNormalChange(t *testing.T) {
	needMac(t)
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Liste.xlsx", "v1", a, b)
	opened(t, b, "Liste.xlsx", time.Now().Add(-10*time.Minute))
	a.Write("Liste.xlsx", "v2 anna")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	opened(t, b, "Liste.xlsx", time.Now().Add(time.Second)) // reopened after the update
	b.Write("Liste.xlsx", "v3 bernd on top of anna")
	w.sync(b, state.Synced)
	if len(copiesOf(b, "Liste.xlsx")) != 0 || b.Read("Liste.xlsx") != "v3 bernd on top of anna" {
		t.Errorf("files %v", files(b))
	}
}

// Files never opened in an application (scripts, AI agents) are not affected.
func TestStaleSave_NeverOpenedIsNormalChange(t *testing.T) {
	needMac(t)
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("data.bin", "v1", a, b)
	a.Write("data.bin", "v2")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)
	b.Write("data.bin", "v3 from a script")
	w.sync(b, state.Synced)
	if len(copiesOf(b, "data.bin")) != 0 {
		t.Error("unexpected copy")
	}
}
