package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLock_ExclusiveAndReleasable(t *testing.T) {
	dir := t.TempDir()
	l, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("second acquire: %v, want ErrLocked", err)
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	l2, err := Acquire(dir)
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	l2.Release()
}

// A11 (lock part): a lock left by a crashed process is taken over.
func TestLock_StaleLockOfDeadProcessIsTakenOver(t *testing.T) {
	dir := t.TempDir()
	host, _ := os.Hostname()
	b, _ := json.Marshal(lockInfo{PID: 999999, Host: host, Time: time.Now().Add(-time.Hour)})
	if err := os.WriteFile(filepath.Join(dir, "lock"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := Acquire(dir)
	if err != nil {
		t.Fatalf("stale lock not taken over: %v", err)
	}
	l.Release()
}

func TestLock_LockOfOtherHostIsRespected(t *testing.T) {
	dir := t.TempDir()
	b, _ := json.Marshal(lockInfo{PID: 999999, Host: "some-other-host", Time: time.Now()})
	os.WriteFile(filepath.Join(dir, "lock"), b, 0o644)
	if _, err := Acquire(dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("got %v, want ErrLocked", err)
	}
}

func TestStatus_SaveLoad(t *testing.T) {
	dir := t.TempDir()
	r := Result{Repo: "/x", Status: Problem, Messages: []Message{{Code: "forbidden_char", Path: "a:b", Detail: ":"}}}
	if err := Save(dir, r); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || got.Status != Problem || len(got.Messages) != 1 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestDeferredRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if d, err := LoadDeferred(dir); err != nil || d != nil {
		t.Fatalf("empty: %v %v", d, err)
	}
	in := []Deferred{{Path: "b.xlsx", Old: "abc"}, {Path: "a.docx", Old: ""}}
	if err := SaveDeferred(dir, in); err != nil {
		t.Fatal(err)
	}
	out, err := LoadDeferred(dir)
	if err != nil || len(out) != 2 || out[0].Path != "a.docx" {
		t.Fatalf("got %v %v", out, err)
	}
	if err := SaveDeferred(dir, nil); err != nil {
		t.Fatal(err)
	}
	if d, _ := LoadDeferred(dir); d != nil {
		t.Error("file not removed")
	}
}

func TestArrivalsTTL(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	in := map[string]Arrival{
		"new.txt": {Path: "new.txt", Time: now.Add(-time.Hour), Old: "a"},
		"old.txt": {Path: "old.txt", Time: now.Add(-48 * time.Hour), Old: "b"},
	}
	if err := SaveArrivals(dir, in); err != nil {
		t.Fatal(err)
	}
	got, err := LoadArrivals(dir, now, 24*time.Hour)
	if err != nil || len(got) != 1 || got["new.txt"].Old != "a" {
		t.Fatalf("got %v %v", got, err)
	}
}

func TestLogRotatesAndSkipsRepeats(t *testing.T) {
	dir := t.TempDir()
	r := Result{Status: Synced, Head: "0123456789", Time: time.Now(),
		Messages: []Message{{Code: "conflict_copy_created", Path: "a.txt", Detail: "a (conflict).txt", Params: map[string]string{"cause": "stale_save", "by": "anna"}}}}
	if err := AppendLog(dir, r); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, LogName))
	if !strings.Contains(string(b), "synced 0123456\n    conflict_copy_created: a.txt: a (conflict).txt (by=anna, cause=stale_save)\n") {
		t.Errorf("log:\n%s", b)
	}
	r2 := r
	r2.Time = r.Time.Add(time.Minute)
	if !Same(r, r2) {
		t.Error("same result with another time should count as same")
	}
	r2.Status = Pending
	if Same(r, r2) {
		t.Error("different status counts as same")
	}
	big := make([]byte, maxLogSize+1)
	os.WriteFile(filepath.Join(dir, LogName), big, 0o644)
	if err := AppendLog(dir, r); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(dir, LogName+".1")); err != nil || fi.Size() != maxLogSize+1 {
		t.Errorf("not rotated: %v", err)
	}
}
