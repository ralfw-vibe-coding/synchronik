package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"time"
)

// Earlier versions (screen 7): the GUI only passes "synk versions" and "synk restore"
// through.

// Files lists the files and the deleted files of a folder.
func (s *Synk) Files(folder string) (json.RawMessage, error) {
	return s.jsonOf(30*time.Second, "versions", folder, "--json")
}

// Versions lists the earlier versions of a file, newest first.
func (s *Synk) Versions(folder, file string) (json.RawMessage, error) {
	return s.jsonOf(30*time.Second, "versions", folder, file, "--json")
}

func (s *Synk) jsonOf(timeout time.Duration, args ...string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := s.strict(ctx, args...)
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, fmt.Errorf("synk %s: no valid answer", args[0])
	}
	return out, nil
}

// RestoreVersion brings back a version of a file and syncs the folder in the background,
// so the others get it.
func (s *Synk) RestoreVersion(folder, file, commit string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute) // LFS files may need downloading
	defer cancel()
	if _, err := s.strict(ctx, "restore", folder, file, "--version", commit); err != nil {
		return err
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_, _ = s.run(ctx, "sync", folder)
	}()
	return nil
}

// OpenVersion writes a version to a temporary folder and opens it with its program, to
// look at it. The name says which version it is; the folder itself is not touched.
func (s *Synk) OpenVersion(folder, file, commit string, when time.Time) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	ext := path.Ext(file)
	name := fmt.Sprintf("%s (%s)%s", path.Base(file[:len(file)-len(ext)]), when.Local().Format("2006-01-02 15-04"), ext)
	dir := filepath.Join(os.TempDir(), "Synchronik versions", commit[:min(len(commit), 12)])
	out := filepath.Join(dir, name)
	if _, err := os.Stat(out); err != nil {
		if _, err := s.strict(ctx, "restore", folder, file, "--version", commit, "--to", out); err != nil {
			return err
		}
		_ = os.Chmod(out, 0o444) // a look, not a place to work: changes would get lost
	}
	return s.OpenFile(out)
}
