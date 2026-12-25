package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// checkCause checks the explanation of a new conflicted copy of orig (F34).
func checkCause(t *testing.T, r state.Result, orig, cause, by string) {
	t.Helper()
	for _, m := range r.Messages {
		if m.Code == MsgConflictCopyCreated && m.Path == orig {
			if m.Params["cause"] != cause || m.Params["by"] != by || m.Params["at"] == "" {
				t.Errorf("explanation of %s: %v, want cause %s by %s", orig, m.Params, cause, by)
			}
			return
		}
	}
	t.Errorf("no conflicted copy of %s in %+v", orig, r.Messages)
}

// F34: a conflicted copy carries its cause; every clone can read it from the history.
func TestF34_ConflictIsExplainedEverywhere(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Angebot.docx", "v1", a, b)
	a.Write("Angebot.docx", "anna")
	b.Write("Angebot.docx", "bernd")
	w.sync(a, state.Synced)
	r := w.sync(b, state.Conflict)
	checkCause(t, r, "Angebot.docx", plan.CauseConcurrentEdit, "anna")
	if msg := lastMessage(b); !strings.Contains(msg, "Synk-Conflict: Angebot (conflict ") || !strings.Contains(msg, " | concurrent_edit | anna | ") {
		t.Errorf("merge commit:\n%s", msg)
	}
	w.converge(a, b)

	open, err := w.eng.Conflicts(context.Background(), a.Dir) // anna did not make the copy
	if err != nil {
		t.Fatal(err)
	}
	infos := open["Angebot.docx"]
	if len(infos) != 1 || infos[0].Cause != plan.CauseConcurrentEdit || infos[0].By != "anna" || infos[0].At.IsZero() {
		t.Errorf("conflicts at anna: %+v", open)
	}
}

// The log gets an entry when something changes, not for every quiet pass.
func TestLogRecordsChangesOnly(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	logFile := filepath.Join(a.Dir, ".git", "synk", state.LogName)
	lines := func() int {
		b, _ := os.ReadFile(logFile)
		return strings.Count(string(b), "\n")
	}
	a.Write("x.txt", "x")
	w.sync(a, state.Synced)
	n := lines()
	if n == 0 {
		t.Fatal("nothing logged")
	}
	w.sync(a, state.Synced)
	w.sync(a, state.Synced)
	if lines() != n {
		t.Errorf("quiet passes were logged")
	}
	a.Write("y.txt", "y")
	w.sync(a, state.Synced)
	if lines() == n {
		t.Errorf("new commit not logged")
	}
}

// Pause and resume, and status without running a pass.
func TestPauseResumeStatus(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	ctx := context.Background()
	if r := w.eng.Status(ctx, a.Dir); r.Status != state.Unknown {
		t.Errorf("status before the first pass: %q", r.Status)
	}
	w.sync(a, state.Synced)
	if err := w.eng.Pause(ctx, a.Dir); err != nil {
		t.Fatal(err)
	}
	if r := w.eng.Status(ctx, a.Dir); r.Status != state.Paused {
		t.Errorf("status right after pause: %q", r.Status)
	}
	a.Write("x.txt", "x")
	w.sync(a, state.Paused)
	if tracked(a) != "" {
		t.Errorf("committed while paused")
	}
	if err := w.eng.Resume(ctx, a.Dir); err != nil {
		t.Fatal(err)
	}
	if err := w.eng.Resume(ctx, a.Dir); err != nil {
		t.Errorf("second resume: %v", err)
	}
	w.sync(a, state.Synced)
	if r := w.eng.Status(ctx, a.Dir); r.Status != state.Synced || r.Head != a.Head() {
		t.Errorf("status %+v", r)
	}
}

// waiting_for_quiet_time says when the changes may be committed, so watch can come back then.
func TestWaitingReportsReadyTime(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	setQuiet(a, "1h")
	a.Write("x.txt", "x")
	r := w.sync(a, state.Pending)
	at := ReadyAt(r)
	if at.IsZero() || at.Sub(r.Time) < 59*60e9 || at.Sub(r.Time) > 61*60e9 {
		t.Errorf("ready at %v, pass at %v", at, r.Time)
	}
}
