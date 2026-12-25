package fsx

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestChangeTimeIgnoresBackdatedMtime(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(p)
	ct := ChangeTime(fi)
	if runtime.GOOS == "windows" {
		if !ct.Equal(fi.ModTime()) {
			t.Error("windows: change time should be the modification time")
		}
		return
	}
	if time.Since(ct) > time.Minute {
		t.Errorf("change time %v follows the backdated mtime", ct)
	}
}

func TestOpenFiles(t *testing.T) {
	dir := t.TempDir()
	openP, closedP := filepath.Join(dir, "open.txt"), filepath.Join(dir, "closed.txt")
	os.WriteFile(openP, []byte("x"), 0o644)
	os.WriteFile(closedP, []byte("x"), 0o644)
	f, err := os.Open(openP)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := OpenFiles(context.Background(), []string{openP, closedP})
	if err != nil {
		t.Fatal(err)
	}
	if got[closedP] {
		t.Error("closed file reported as open")
	}
	if runtime.GOOS == "darwin" && !got[openP] {
		t.Error("open file not detected")
	}
}
