package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"synchronik/internal/plan"
	"synchronik/internal/state"
	"synchronik/internal/testenv"
)

func setQuiet(c *testenv.Clone, d string) { c.Git("config", "synk.quietTime", d) }

func clean(t *testing.T, c *testenv.Clone) {
	t.Helper()
	if st := c.Git("status", "--porcelain"); st != "" {
		t.Errorf("%s: work tree not clean:\n%s", c.User, st)
	}
}

// A8: while the quiet time runs, nothing is committed.
func TestA8_QuietTimeHoldsBackHalfWrittenFiles(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	setQuiet(a, "1h")
	a.Write("bericht.txt", "halb geschrieben")
	r := w.sync(a, state.Pending)
	if !hasMessage(r, MsgWaitingForQuiet, "") || tracked(a) != "" {
		t.Fatalf("messages %+v, files %q", r.Messages, tracked(a))
	}
	setQuiet(a, "0")
	w.sync(a, state.Synced)
	if !strings.Contains(tracked(a), "bericht.txt") {
		t.Error("not committed after the quiet time")
	}
}

// A8: the quiet time is measured from the last change.
func TestA8_CommitAfterQuietTimeElapsed(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	setQuiet(a, "1s")
	a.Write("x.txt", "1")
	w.sync(a, state.Pending)
	time.Sleep(1200 * time.Millisecond)
	w.sync(a, state.Synced)
}

// A8: a file that disappears briefly during "safe save" is not committed as deleted.
func TestA8_FreshDeletionWaits(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write("d/x.txt", "1")
	w.sync(a, state.Synced)
	setQuiet(a, "1h")
	a.Remove("d/x.txt")
	w.sync(a, state.Pending)
	if !strings.Contains(tracked(a), "d/x.txt") {
		t.Error("deletion committed during quiet time")
	}
}

// A9: an incoming change to a file that is open (Office lock file) waits until it is closed.
func TestA9_OpenFileByLockFile(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Bericht.docx", "v1", a, b)

	b.Write("~$Bericht.docx", "lock") // Word has the file open at Bernd
	a.Write("Bericht.docx", "v2 von anna")
	a.Write("andere.txt", "kommt sofort")
	w.sync(a, state.Synced)
	r := w.sync(b, state.Pending)
	if !hasMessage(r, MsgUpdateDeferred, "Bericht.docx") {
		t.Fatalf("messages %+v", r.Messages)
	}
	if b.Read("Bericht.docx") != "v1" || b.Read("andere.txt") != "kommt sofort" || b.Head() != a.Head() {
		t.Fatal("open file touched or other files not updated")
	}
	clean(t, b)
	w.sync(b, state.Pending) // still open: stays deferred, nothing is committed back
	if b.Head() != a.Head() {
		t.Error("deferred file was committed as a local change")
	}

	b.Remove("~$Bericht.docx") // Word closed
	w.sync(b, state.Synced)
	if b.Read("Bericht.docx") != "v2 von anna" {
		t.Error("new version not written after closing")
	}
	clean(t, b)
}

// A9: saved while open: the local version becomes a conflicted copy.
func TestA9_SavedWhileOpenGivesConflictCopy(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Tabelle.xlsx", "v1", a, b)

	b.Write(".~lock.Tabelle.xlsx#", "lock") // LibreOffice
	a.Write("Tabelle.xlsx", "v2 anna")
	w.sync(a, state.Synced)
	w.sync(b, state.Pending)

	b.Write("Tabelle.xlsx", "v2 bernd") // Bernd saves
	b.Remove(".~lock.Tabelle.xlsx#")    // and closes
	r := w.sync(b, state.Conflict)
	if !hasMessage(r, MsgConflictCopyCreated, "Tabelle.xlsx") {
		t.Fatalf("messages %+v", r.Messages)
	}
	checkCause(t, r, "Tabelle.xlsx", plan.CauseEditedWhileDeferred, "anna")
	if st := b.Git("status", "--porcelain"); st != "" {
		t.Errorf("copy not committed in the same pass: %q", st)
	}
	cp := copiesOf(b, "Tabelle.xlsx")
	if b.Read("Tabelle.xlsx") != "v2 anna" || len(cp) != 1 || b.Read(cp[0]) != "v2 bernd" {
		t.Fatalf("files %v", files(b))
	}
	w.converge(a, b)
	if len(copiesOf(a, "Tabelle.xlsx")) != 1 {
		t.Error("anna did not get the copy")
	}
}

// A9 with a real open handle (lsof); macOS only, where lsof is always present.
func TestA9_OpenFileByHandle(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("lsof check is tested on macOS")
	}
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("bild.png", "v1", a, b)
	f, err := os.Open(b.Path("bild.png"))
	if err != nil {
		t.Fatal(err)
	}
	a.Write("bild.png", "v2")
	w.sync(a, state.Synced)
	w.sync(b, state.Pending)
	if b.Read("bild.png") != "v1" {
		t.Error("open file overwritten")
	}
	f.Close()
	w.sync(b, state.Synced)
	if b.Read("bild.png") != "v2" {
		t.Error("not updated after close")
	}
}

// An incoming change to a file with a local edit that waits for the quiet time is
// deferred instead of blocking the whole update; afterwards the local edit becomes a copy.
func TestIncomingChangeMeetsUnsettledLocalEdit(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("x.txt", "0\n", a, b)
	w.shared("y.txt", "0\n", a, b)

	setQuiet(b, "1h")
	b.Write("x.txt", "bernd tippt noch\n")
	a.Write("x.txt", "anna\n")
	a.Write("y.txt", "anna\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Pending)
	if b.Read("x.txt") != "bernd tippt noch\n" || b.Read("y.txt") != "anna\n" {
		t.Fatal("local edit touched or other update missing")
	}
	setQuiet(b, "0")
	w.sync(b, state.Conflict)
	if b.Read("x.txt") != "anna\n" || len(copiesOf(b, "x.txt")) != 1 {
		t.Errorf("files %v", files(b))
	}
}

// Same situation, but the two edits touch different lines of a text file: they are merged
// and no copy is made.
func TestIncomingChangeMeetsUnsettledLocalEdit_MergedWhenTextDiffers(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("x.md", "# titel\n\nzeile 3\nzeile 4\nzeile 5\n", a, b)

	setQuiet(b, "1h")
	b.Write("x.md", "# titel\n\nzeile 3\nzeile 4\nzeile 5 bernd\n")
	a.Write("x.md", "# titel\n\nzeile 3 anna\nzeile 4\nzeile 5\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Pending)
	setQuiet(b, "0")
	r := w.sync(b, state.Synced)
	if !hasMessage(r, MsgUpdateMerged, "x.md") {
		t.Errorf("messages %+v", r.Messages)
	}
	want := "# titel\n\nzeile 3 anna\nzeile 4\nzeile 5 bernd\n"
	if b.Read("x.md") != want || len(copiesOf(b, "x.md")) != 0 {
		t.Fatalf("x.md %q, files %v", b.Read("x.md"), files(b))
	}
	w.converge(a, b)
	if a.Read("x.md") != want {
		t.Errorf("anna has %q", a.Read("x.md"))
	}
	clean(t, b)
}

// Deleted on the server while open locally: the file stays until closed, and is not
// committed back as a new file in the meantime.
func TestDeletionOfOpenFileIsDeferred(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Notiz.docx", "v1", a, b)
	b.Write("~$Notiz.docx", "lock")
	a.Remove("Notiz.docx")
	w.sync(a, state.Synced)
	w.sync(b, state.Pending)
	w.sync(b, state.Pending)
	if !b.Exists("Notiz.docx") || strings.Contains(b.Git("ls-files"), "Notiz.docx") {
		t.Fatal("open file removed, or committed back")
	}
	b.Remove("~$Notiz.docx")
	w.sync(b, state.Synced)
	if b.Exists("Notiz.docx") {
		t.Error("file not removed after closing")
	}
	clean(t, b)
}

// A new local file that is not settled yet and a new file of the same name from the server.
func TestIncomingNewFileMeetsUnsettledLocalFile(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("start.txt", "x\n", a, b)
	setQuiet(b, "1h")
	b.Write("neu.txt", "bernd\n")
	a.Write("neu.txt", "anna\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Pending)
	if b.Read("neu.txt") != "bernd\n" {
		t.Fatal("local file overwritten")
	}
	setQuiet(b, "0")
	w.sync(b, state.Conflict)
	if b.Read("neu.txt") != "anna\n" || len(copiesOf(b, "neu.txt")) != 1 {
		t.Errorf("files %v", files(b))
	}
}

// Without the open-handle check (no lsof), synk says so instead of silently relying on
// lock files only.
func TestOpenFileCheckUnavailableIsReported(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not in PATH")
	}
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("x.txt", "1", a, b)
	a.Write("x.txt", "2")
	w.sync(a, state.Synced)

	t.Setenv("PATH", filepath.Dir(gitPath))
	if _, err := exec.LookPath("lsof"); err == nil {
		t.Skip("lsof is in the same folder as git")
	}
	r := w.sync(b, state.Synced) // the update itself goes through
	if !hasMessage(r, MsgOpenCheckFailed, "") || b.Read("x.txt") != "2" {
		t.Errorf("messages %+v", r.Messages)
	}
}
