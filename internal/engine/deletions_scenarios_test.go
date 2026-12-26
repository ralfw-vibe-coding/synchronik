package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"synchronik/internal/state"
	"synchronik/internal/testenv"
)

// manyFiles creates n files under dir at c.
func manyFiles(c *testenv.Clone, dir string, n int) {
	for i := 0; i < n; i++ {
		c.Write(fmt.Sprintf("%s/datei-%02d.txt", dir, i), fmt.Sprintf("Inhalt %d\n", i))
	}
}

func countUnder(c *testenv.Clone, dir string) int {
	n := 0
	for _, f := range files(c) {
		if strings.HasPrefix(f, dir+"/") {
			n++
		}
	}
	return n
}

// A5: A deletes 80 files and changes 2: the changes arrive at B, the deletions not.
// After confirmation the deletions arrive too.
func TestA5_MassDeletionIsHeldBack(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	manyFiles(a, "Archiv", 80)
	a.Write("eins.txt", "1\n")
	a.Write("zwei.txt", "2\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	if err := os.RemoveAll(a.Path("Archiv")); err != nil {
		t.Fatal(err)
	}
	a.Write("eins.txt", "1 geändert\n")
	a.Write("zwei.txt", "2 geändert\n")
	r := w.sync(a, state.Problem)
	if !hasMessage(r, MsgDeletionsHeld, "") || r.Messages[0].Detail != "80" {
		t.Fatalf("messages %+v", r.Messages)
	}
	if msg := lastMessage(a); !strings.HasPrefix(msg, "synk: 2 modified\n") {
		t.Errorf("changes commit: %q", msg)
	}
	w.sync(a, state.Problem) // stays held over further passes

	w.sync(b, state.Synced)
	if b.Read("eins.txt") != "1 geändert\n" || countUnder(b, "Archiv") != 80 {
		t.Fatalf("bernd: eins=%q, archive files %d", b.Read("eins.txt"), countUnder(b, "Archiv"))
	}

	pending, err := w.eng.PendingDeletions(context.Background(), a.Dir)
	if err != nil || len(pending) != 80 {
		t.Fatalf("pending %d, %v", len(pending), err)
	}
	if n, err := w.eng.ConfirmDeletions(context.Background(), a.Dir); n != 80 || err != nil {
		t.Fatalf("confirm: %d, %v", n, err)
	}
	if msg := lastMessage(a); !strings.HasPrefix(msg, "synk: 80 deleted\n\nSynk-Kind: deletions\n") {
		t.Errorf("deletions commit: %q", msg)
	}
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)
	if b.Exists("Archiv") {
		t.Error("deletions did not arrive after confirmation")
	}
}

// A5 (revert): held-back deletions can be taken back.
func TestA5_RevertHeldDeletions(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	manyFiles(a, "Archiv", 60)
	w.sync(a, state.Synced)
	os.RemoveAll(a.Path("Archiv"))
	w.sync(a, state.Problem)
	if n, err := w.eng.RevertDeletions(context.Background(), a.Dir); n != 60 || err != nil {
		t.Fatalf("revert: %d, %v", n, err)
	}
	if a.Read("Archiv/datei-07.txt") != "Inhalt 7\n" {
		t.Error("file not restored")
	}
	w.sync(a, state.Synced)
}

// A6: moving a folder with 80 files is synchronized without asking.
func TestA6_MoveIsNotADeletion(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	manyFiles(a, "Alt", 80)
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	if err := os.Rename(a.Path("Alt"), a.Path("Projekte/Neu")); err != nil {
		if err := os.MkdirAll(a.Path("Projekte"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(a.Path("Alt"), a.Path("Projekte/Neu")); err != nil {
			t.Fatal(err)
		}
	}
	w.sync(a, state.Synced)
	if msg := lastMessage(a); !strings.HasPrefix(msg, "synk: 80 renamed\n") {
		t.Errorf("commit: %q", msg)
	}
	w.sync(b, state.Synced)
	if b.Exists("Alt") || countUnder(b, "Projekte/Neu") != 80 {
		t.Error("move did not arrive")
	}
}

// Few deletions go through, in a commit of their own.
func TestSmallDeletionGoesThroughSeparately(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("weg.txt", "x\n")
	a.Write("bleibt.txt", "1\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	a.Remove("weg.txt")
	a.Write("bleibt.txt", "2\n")
	w.sync(a, state.Synced)
	log := a.Git("log", "-2", "--format=%s")
	if log != "synk: 1 deleted\nsynk: 1 modified\n" {
		t.Errorf("commits:\n%s", log)
	}
	w.sync(b, state.Synced)
	if b.Exists("weg.txt") {
		t.Error("deletion did not arrive")
	}
}

// The threshold is configurable per folder.
func TestDeleteThresholdConfig(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	manyFiles(a, "d", 3)
	w.sync(a, state.Synced)
	a.Git("config", "synk.deleteThreshold", "2")
	os.RemoveAll(a.Path("d"))
	w.sync(a, state.Problem)
}

// I5: a vanished folder pauses the sync.
func TestFolderMissingPauses(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	moved := a.Dir + "-weg"
	if err := os.Rename(a.Dir, moved); err != nil {
		t.Fatal(err)
	}
	r := w.eng.Sync(context.Background(), a.Dir)
	if r.Status != state.Paused || !hasMessage(r, MsgFolderMissing, "") {
		t.Errorf("status %q %+v", r.Status, r.Messages)
	}
}

// A folder whose .git is gone must never be synchronized into an enclosing repository.
func TestMissingGitDirNeverUsesParentRepo(t *testing.T) {
	w := newEmptyWorld(t)
	a := w.add("anna")
	parent := w.env.Clone("parent") // an unrelated repository around the folder
	inner := filepath.Join(parent.Dir, "anna")
	if err := os.Rename(a.Dir, inner); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(inner, ".git")); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(inner, "x.txt"), []byte("x"), 0o644)
	before, _ := parent.TryGit("log", "--oneline")
	r := w.eng.Sync(context.Background(), inner)
	if r.Status != state.Error || !hasMessage(r, MsgNotASynkFolder, "") {
		t.Errorf("status %q %+v", r.Status, r.Messages)
	}
	if out, _ := parent.TryGit("log", "--oneline"); out != before {
		t.Errorf("parent repository got commits:\n%s", out)
	}
}
