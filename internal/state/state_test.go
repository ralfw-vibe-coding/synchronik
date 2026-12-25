package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
