package engine

import (
	"os"
	"strings"
	"testing"
	"time"

	"synchronik/internal/state"
)

func moveFile(t *testing.T, from, to string) {
	t.Helper()
	if err := os.MkdirAll(to[:strings.LastIndex(to, "/")], 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

// Moving files into a subfolder is one commit with renames, not "added" and "deleted".
func TestMove_IsOneRenameCommit(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("a.txt", "a\n")
	a.Write("b.txt", "b\n")
	w.sync(a, state.Synced)
	before := commitCount(a)

	moveFile(t, a.Path("a.txt"), a.Path("Ordner/a.txt"))
	moveFile(t, a.Path("b.txt"), a.Path("Ordner/b.txt"))
	w.sync(a, state.Synced)

	if n := commitCount(a) - before; n != 1 {
		t.Fatalf("%d commits for the move", n)
	}
	if msg := lastMessage(a); !strings.HasPrefix(msg, "synk: 2 renamed\n") {
		t.Errorf("commit message %q", msg)
	}
	w.sync(b, state.Synced)
	if b.Exists("a.txt") || b.Read("Ordner/b.txt") != "b\n" {
		t.Error("move did not arrive")
	}
}

// The moved file is quiet, the folder it left is not (its change time is newer):
// the deletion still goes along with the move instead of following later.
func TestMove_DeletionGoesAlongWithTheNewFile(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write("a.txt", "a\n")
	w.sync(a, state.Synced)
	a.Git("config", "synk.quietTime", "1s")
	before := commitCount(a)

	moveFile(t, a.Path("a.txt"), a.Path("Ordner/a.txt"))
	time.Sleep(1200 * time.Millisecond)
	a.Write("neu.txt", "neu\n")   // touches the top folder: its deletion is not settled yet
	r := w.sync(a, state.Pending) // neu.txt waits

	if n := commitCount(a) - before; n != 1 {
		t.Fatalf("%d commits", n)
	}
	if msg := lastMessage(a); !strings.HasPrefix(msg, "synk: 1 renamed\n") {
		t.Errorf("commit message %q", msg)
	}
	if !hasMessage(r, MsgWaitingForQuiet, "") || r.Messages[0].Detail != "1" {
		t.Errorf("messages %+v", r.Messages)
	}
}

// Moving many files is not a mass deletion (F13).
func TestMove_ManyFilesAreNotHeldAsDeletions(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	manyFiles(a, "Archiv", 80)
	w.sync(a, state.Synced)

	if err := os.Rename(a.Path("Archiv"), a.Path("Altes Archiv")); err != nil {
		t.Fatal(err)
	}
	r := w.sync(a, state.Synced)
	if hasMessage(r, MsgDeletionsHeld, "") {
		t.Fatalf("move held as deletions: %+v", r.Messages)
	}
	if msg := lastMessage(a); !strings.HasPrefix(msg, "synk: 80 renamed\n") {
		t.Errorf("commit message %q", msg)
	}
}
