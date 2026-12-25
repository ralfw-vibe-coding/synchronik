package fsx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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
	if len(got[closedP]) > 0 {
		t.Error("closed file reported as open")
	}
	if runtime.GOOS == "darwin" && (len(got[openP]) == 0 || !strings.HasPrefix(got[openP][0], "fsx.test")) {
		t.Errorf("open file not detected with its process: %q", got[openP])
	}
}

func TestLastOpened(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS only")
	}
	p := filepath.Join(t.TempDir(), "f.txt")
	os.WriteFile(p, []byte("x"), 0o644)
	if _, ok := LastOpened(p); ok {
		t.Error("never opened, but got a time")
	}
	// 2026-12-24 12:00:00 UTC = 1798113600 = 0x6B2D0940, nanoseconds 0.
	if err := exec.Command("/usr/bin/xattr", "-wx", "com.apple.lastuseddate#PS", "40092D6B000000000000000000000000", p).Run(); err != nil {
		t.Fatal(err)
	}
	got, ok := LastOpened(p)
	if !ok || got.Unix() != 1798113600 {
		t.Errorf("got %v %v", got, ok)
	}
}
