package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"synchronik/internal/plan"
)

// AddOptions configure "synk add".
type AddOptions struct {
	Remote    string // remote URL (or local path in tests)
	Dir       string // local folder; must not exist or be empty
	Profile   string // profile that owns the folder
	UserName  string // commit author name (later: from the GitLab account)
	UserEmail string // commit author email
	// FullHistory clones all versions of the non-LFS files (F31). Default is a partial
	// clone that loads old versions only when needed (N2).
	FullHistory bool
	// ReadOnly marks a folder of an account that may only read (F14): synk never commits
	// there and does not add its .gitattributes.
	ReadOnly bool
}

// Add clones a repository into a folder and prepares it for synchronization.
// It returns the absolute folder path. If it fails, it removes what it created, so the
// same command can simply be run again: the folder was empty before, and nothing in it
// is the user's.
func (e Engine) Add(ctx context.Context, o AddOptions) (_ string, err error) {
	dir, err := filepath.Abs(o.Dir)
	if err != nil {
		return "", err
	}
	nonEmpty, err := pathExistsNonEmpty(dir)
	if err != nil {
		return "", err
	}
	if nonEmpty {
		return "", fmt.Errorf("folder %s exists and is not empty", dir)
	}
	// Check Git LFS first: without it the clone could not be finished.
	if _, lerr := e.run(ctx, "", "lfs", "version"); lerr != nil {
		return "", fmt.Errorf("%w: Git LFS is not installed (https://git-lfs.com)", errLFS)
	}
	_, statErr := os.Stat(dir)
	existed := statErr == nil
	defer func() {
		if err == nil {
			return
		}
		_ = os.RemoveAll(dir)
		if existed {
			_ = os.Mkdir(dir, 0o755)
		}
	}()
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	// Clone from the current directory, so relative remote paths work. No checkout yet:
	// settings and LFS filters must be in place before files are written.
	// --no-local makes local paths (tests) behave like servers, including partial clone.
	args := []string{"clone", "-q", "--no-local", "--no-checkout"}
	if !o.FullHistory {
		args = append(args, "--filter=blob:none")
	}
	args = append(e.credentialArgs(o.Remote, o.Profile), args...)
	if _, err := e.run(ctx, "", append(args, "--", o.Remote, dir)...); err != nil {
		return "", err
	}

	settings := append(repoSettings(), lfsSettings()...)
	settings = append(settings, [2]string{"synk.profile", o.Profile})
	if o.ReadOnly {
		settings = append(settings, [2]string{"synk.readOnly", "true"})
	}
	if o.UserName != "" {
		settings = append(settings, [2]string{"user.name", o.UserName})
	}
	if o.UserEmail != "" {
		settings = append(settings, [2]string{"user.email", o.UserEmail})
	}
	for _, kv := range settings {
		if _, err := e.run(ctx, dir, "config", kv[0], kv[1]); err != nil {
			return "", err
		}
	}
	cfg, err := e.localConfig(ctx, dir)
	if err != nil {
		return "", err
	}
	if err := e.ensureLFS(ctx, dir, cfg); err != nil {
		return "", err
	}
	if err := e.ensureCredentialHelper(ctx, dir, cfg); err != nil {
		return "", err
	}

	// The branch to synchronize: the remote's default branch, or the initial branch of an empty clone.
	branch, err := e.run(ctx, dir, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return "", err
	}
	if _, err := e.run(ctx, dir, "config", "synk.branch", strings.TrimSpace(branch)); err != nil {
		return "", err
	}

	// Check out the files (the folder is new, nothing local can be overwritten).
	head, err := e.revParse(ctx, dir, "HEAD")
	if err != nil {
		return "", err
	}
	if head != "" {
		if _, err := e.run(ctx, dir, "read-tree", "-u", "--reset", "HEAD"); err != nil {
			return "", err
		}
	}
	markPruned(filepath.Join(dir, ".git", "synk"))
	if err := e.writeExcludes(ctx, dir); err != nil {
		return "", err
	}
	if !o.ReadOnly {
		if err := e.addAttributes(ctx, dir, strings.TrimSpace(branch)); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// addAttributes writes the managed LFS block into .gitattributes and, if that changed the
// file, commits and pushes it right away: before anyone adds files, and before several
// new members commit the same change at once. If the push fails (offline, someone was
// faster), the next sync pass sends or merges the commit as usual.
func (e Engine) addAttributes(ctx context.Context, dir, branch string) error {
	if err := writeAttributes(dir); err != nil {
		return err
	}
	out, err := e.run(ctx, dir, "status", "--porcelain", "--", ".gitattributes")
	if err != nil || strings.TrimSpace(out) == "" {
		return err
	}
	if _, err := e.run(ctx, dir, "add", "--", ".gitattributes"); err != nil {
		return err
	}
	msg := plan.CommitMessage("synk: set up .gitattributes", plan.KindChanges, e.Host, e.Version)
	if _, err := e.runIn(ctx, dir, msg, "commit", "-q", "--no-verify", "-F", "-"); err != nil {
		return err
	}
	_, _ = e.run(ctx, dir, "push", "-q", "origin", "HEAD:refs/heads/"+branch)
	return nil
}

func (e Engine) writeExcludes(ctx context.Context, dir string) error {
	out, err := e.run(ctx, dir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	p := filepath.Join(strings.TrimSpace(out), "info", "exclude")
	old, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	updated := plan.UpsertManagedBlock(string(old), plan.ExcludeBlock())
	if updated == string(old) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(updated), 0o644)
}
