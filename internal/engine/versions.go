package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"synchronik/internal/plan"
)

// Earlier versions (F16, GUI screen 7, architecture 6.10): every committed state of a
// file is in the history. "synk versions" lists them, "synk restore" brings one back as
// a new commit (nothing is rewritten, the restored-over version stays in the history).

// ErrNotCommitted: the file has changes that are not committed yet; restoring now would
// overwrite them (I2).
var ErrNotCommitted = errors.New("the file has changes that are not synced yet; wait until they are sent, then restore")

// ErrNameTaken: a deleted file cannot come back because something else has its name now.
var ErrNameTaken = errors.New("a file or folder with this name exists and is not part of the folder's history; rename it first")

// FileList is what the versions screen offers: the files of the folder and the files
// that were deleted (they can be brought back).
type FileList struct {
	Files   []string           `json:"files"`
	Deleted []plan.DeletedFile `json:"deleted"`
	Counts  map[string]int     `json:"counts"` // number of versions per path (files and deleted files)
}

// Files lists the tracked files and the deleted files of a folder.
func (e Engine) Files(ctx context.Context, dir string) (FileList, error) {
	l := FileList{Files: []string{}, Deleted: []plan.DeletedFile{}, Counts: map[string]int{}}
	tracked, err := e.trackedFiles(ctx, dir)
	if err != nil {
		return l, err
	}
	exists := map[string]bool{}
	for _, p := range tracked {
		exists[p] = true
		l.Files = append(l.Files, p)
	}
	head, err := e.revParse(ctx, dir, "HEAD")
	if err != nil || head == "" {
		return l, err
	}
	out, err := e.run(ctx, dir, "log", "--diff-filter=D", "--name-only", "-z", "--no-color", "--format="+plan.DeletedLogFormat, "HEAD", "--")
	if err != nil {
		return l, err
	}
	// Conflicted copies that went away were decisions, not lost files: not offered.
	for _, d := range plan.ParseDeleted(out, exists) {
		if _, _, isCopy := plan.ConflictCopyVersion(d.Path); !isCopy {
			l.Deleted = append(l.Deleted, d)
		}
	}
	// The number of versions per file, from one pass over the history (same options as
	// Versions, without --follow: renames are found per commit).
	out, err = e.run(ctx, dir, "log", "-M100%", "--diff-merges=first-parent", "--raw", "-z", "--no-abbrev", "--no-color",
		"--format="+plan.VersionLogFormat, "HEAD", "--")
	if err != nil {
		return l, err
	}
	l.Counts = plan.CountVersions(out)
	return l, nil
}

// Versions lists the versions of file p, newest first, following renames.
//
// Renames are followed only for unchanged files (-M100%): finding similar files would need
// the old contents, which a partial clone loads from the server. Merges are compared with
// their first parent, so a version that only exists in a merge (text merged by git) is
// listed too.
func (e Engine) Versions(ctx context.Context, dir, p string) ([]plan.Version, error) {
	if err := checkRel(p); err != nil {
		return nil, err
	}
	head, err := e.revParse(ctx, dir, "HEAD")
	if err != nil || head == "" {
		return []plan.Version{}, err
	}
	out, err := e.run(ctx, dir, "--literal-pathspecs", "log", "--follow", "-M100%", "--diff-merges=first-parent",
		"--raw", "-z", "--no-abbrev", "--no-color", "--format="+plan.VersionLogFormat, "HEAD", "--", p)
	if err != nil {
		return nil, err
	}
	vs := plan.ParseVersions(out)
	if vs == nil {
		vs = []plan.Version{}
	}
	entries, err := e.treeEntries(ctx, dir, "HEAD", []string{p})
	if err != nil {
		return nil, err
	}
	plan.MarkCurrent(vs, entries[p].OID)
	return vs, nil
}

// version finds the restorable version of p from commit.
func (e Engine) version(ctx context.Context, dir, p, commit string) (plan.Version, error) {
	vs, err := e.Versions(ctx, dir, p)
	if err != nil {
		return plan.Version{}, err
	}
	for _, v := range vs {
		if (v.Commit == commit || (len(commit) >= 7 && strings.HasPrefix(v.Commit, commit))) && v.Restorable() {
			return v, nil
		}
	}
	return plan.Version{}, fmt.Errorf("%s has no version from commit %s", p, commit)
}

// ExportVersion writes version commit of file p to out (to look at it), without touching
// the folder. LFS files are downloaded if needed.
func (e Engine) ExportVersion(ctx context.Context, dir, p, commit, out string) error {
	v, err := e.version(ctx, dir, p, commit)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return e.writeVersion(ctx, dir, v, out)
}

// RestoreVersion makes version commit of file p the current one again and commits it; the
// next pass sends it. Unsent local changes of p are never overwritten (I2).
func (e Engine) RestoreVersion(ctx context.Context, dir, p, commit string) (plan.Version, error) {
	var v plan.Version
	err := e.withLock(ctx, dir, func() error {
		var err error
		if v, err = e.version(ctx, dir, p, commit); err != nil {
			return err
		}
		if v.Current {
			return nil // nothing to do
		}
		entries, err := e.treeEntries(ctx, dir, "HEAD", []string{p})
		if err != nil {
			return err
		}
		if _, tracked := entries[p]; tracked {
			if err := e.unchanged(ctx, dir, p); err != nil {
				return ErrNotCommitted
			}
		} else if fileExists(abs(dir, p)) {
			return ErrNameTaken
		}
		target := abs(dir, p)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		tmp := filepath.Join(filepath.Dir(target), ".synk-restore-"+v.Commit[:12])
		defer os.Remove(tmp)
		if err := e.writeVersion(ctx, dir, v, tmp); err != nil {
			return err
		}
		if err := os.Rename(tmp, target); err != nil {
			return err
		}
		if _, err := e.run(ctx, dir, "--literal-pathspecs", "add", "--", p); err != nil {
			return err
		}
		return e.commitPaths(ctx, dir, plan.RestoreMessage(p, v.Time), p)
	})
	return v, err
}

// writeVersion writes the content of v to file out, with git's filters (LFS) applied and
// the executable bit of the version.
func (e Engine) writeVersion(ctx context.Context, dir string, v plan.Version, out string) error {
	entries, err := e.treeEntries(ctx, dir, v.Commit, []string{v.Path})
	if err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	switch entries[v.Path].Mode {
	case "100755":
		mode = 0o755
	case "120000": // symbolic link: the content is the target
		target, err := e.run(ctx, dir, "cat-file", "blob", v.Blob)
		if err != nil {
			return err
		}
		_ = os.Remove(out)
		return os.Symlink(target, out)
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	err = e.Git.RunTo(ctx, dir, f, "cat-file", "--filters", v.Commit+":"+v.Path)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Chmod(out, mode)
}

// checkRel accepts only paths inside the folder (no "..", not absolute, not .git).
func checkRel(p string) error {
	if p == "" || !filepath.IsLocal(filepath.FromSlash(p)) || p == ".git" || strings.HasPrefix(p, ".git/") {
		return fmt.Errorf("not a file of the folder: %q", p)
	}
	return nil
}
