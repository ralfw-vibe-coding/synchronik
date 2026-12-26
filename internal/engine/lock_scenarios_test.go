package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"synchronik/internal/state"
)

// A lock that another program holds for a moment during a pass: synk waits (L9).
func TestLock_ShortForeignLockIsWaitedFor(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write("x.txt", "x\n")
	lock := filepath.Join(a.Dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	go func() { time.Sleep(500 * time.Millisecond); os.Remove(lock) }()
	if err := w.eng.stage(context.Background(), a.Dir, []string{"x.txt"}); err != nil {
		t.Fatalf("stage did not wait for the lock: %v", err)
	}
}

// A lock that stays during a pass: "another program is working", not an error.
func TestLock_LastingForeignLockIsBusy(t *testing.T) {
	old := lockWait
	lockWait = 300 * time.Millisecond
	defer func() { lockWait = old }()
	w := newWorld(t)
	a := w.add("anna")
	a.Write("x.txt", "x\n")
	lock := filepath.Join(a.Dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(lock)
	err := w.eng.stage(context.Background(), a.Dir, []string{"x.txt"})
	r := fail(state.Result{}, state.Error, MsgGitError, "", err)
	if r.Status != state.Busy || !hasMessage(r, MsgForeignOperation, "") {
		t.Errorf("status %q %+v", r.Status, r.Messages)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Error("foreign lock must not be removed")
	}
}

// "synk pending" is polled by the GUI while a pass runs: it must not write the index
// (git status would, under the index lock, and make the pass fail).
func TestLock_PendingDoesNotWriteTheIndex(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write("x.txt", "x\n")
	w.sync(a, state.Synced)
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(a.Path("x.txt"), later, later); err != nil { // stale stat data: status would refresh the index
		t.Fatal(err)
	}
	index := filepath.Join(a.Dir, ".git", "index")
	before, _ := os.Stat(index)
	time.Sleep(20 * time.Millisecond)
	if _, err := w.eng.Pending(context.Background(), a.Dir); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(index)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Error("pending rewrote the index")
	}
}
