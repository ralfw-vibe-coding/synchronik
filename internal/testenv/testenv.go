// Package testenv builds isolated Git setups for scenario tests:
// a local bare repository acting as "server" and any number of clones acting as users.
// All git processes use a private global config, so the developer's own Git configuration
// never influences the tests.
package testenv

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"synchronik/internal/git"
)

// Env is one isolated test world.
type Env struct {
	t      testing.TB
	Root   string  // temp directory containing everything
	Remote string  // path of the bare "server" repository
	Git    git.Git // git runner with isolated configuration
}

// New creates an empty bare remote with default branch "main".
//
// Normally everything lives in a temporary directory that is removed after the test.
// With SYNK_TEST_KEEP=1 the test world is kept in <repo>/sandbox/tests/<test name>-<time>
// for inspection (sandbox/ is ignored by git).
func New(t testing.TB) *Env {
	t.Helper()
	root := testRoot(t)
	globalCfg := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(globalCfg, []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	e := &Env{
		t:      t,
		Root:   root,
		Remote: filepath.Join(root, "remote.git"),
		Git: git.Git{Env: []string{
			"GIT_CONFIG_GLOBAL=" + globalCfg,
			"GIT_CONFIG_NOSYSTEM=1",
			"GIT_TERMINAL_PROMPT=0",
		}},
	}
	e.run(root, "config", "--global", "init.defaultBranch", "main")
	e.run(root, "config", "--global", "core.autocrlf", "false")
	e.run(root, "init", "--bare", "-q", e.Remote)
	e.run(e.Remote, "config", "uploadpack.allowFilter", "true") // partial clone, like GitLab
	return e
}

func testRoot(t testing.TB) string {
	if os.Getenv("SYNK_TEST_KEEP") != "1" {
		return t.TempDir()
	}
	_, file, _, _ := runtime.Caller(0)
	repo := filepath.Join(filepath.Dir(file), "..", "..")
	name := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	root := filepath.Join(repo, "sandbox", "tests", name+"-"+time.Now().Format("20060102-150405.000"))
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Logf("test world kept in %s", root)
	return root
}

// Dir returns the folder path for a user (root/user), without creating it.
func (e *Env) Dir(user string) string { return filepath.Join(e.Root, user) }

// Attach wraps an existing folder root/user (e.g. created by synk add) as a Clone.
func (e *Env) Attach(user string) *Clone {
	return &Clone{env: e, User: user, Dir: e.Dir(user)}
}

func (e *Env) run(dir string, args ...string) string {
	e.t.Helper()
	out, err := e.Git.Run(context.Background(), dir, args...)
	if err != nil {
		e.t.Fatalf("%v", err)
	}
	return out
}

// Clone is a working copy of the remote, owned by one user.
type Clone struct {
	env  *Env
	User string
	Dir  string
}

// Clone creates a clone named user (directory root/user) with user.name/email set.
func (e *Env) Clone(user string) *Clone {
	e.t.Helper()
	dir := filepath.Join(e.Root, user)
	e.run(e.Root, "clone", "-q", e.Remote, dir)
	c := &Clone{env: e, User: user, Dir: dir}
	c.Git("config", "user.name", user)
	c.Git("config", "user.email", user+"@example.test")
	return c
}

// Git runs a git command in the clone and fails the test on error.
func (c *Clone) Git(args ...string) string {
	c.env.t.Helper()
	return c.env.run(c.Dir, args...)
}

// Path returns the absolute path of a file in the clone ("/"-separated rel path).
func (c *Clone) Path(rel string) string {
	return filepath.Join(c.Dir, filepath.FromSlash(rel))
}

// Write creates or overwrites a file, creating parent directories.
func (c *Clone) Write(rel, content string) {
	c.env.t.Helper()
	p := c.Path(rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		c.env.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		c.env.t.Fatal(err)
	}
}

// Read returns the content of a file and fails the test if it does not exist.
func (c *Clone) Read(rel string) string {
	c.env.t.Helper()
	b, err := os.ReadFile(c.Path(rel))
	if err != nil {
		c.env.t.Fatal(err)
	}
	return string(b)
}

// Exists reports whether a file or directory exists.
func (c *Clone) Exists(rel string) bool {
	_, err := os.Stat(c.Path(rel))
	return err == nil
}

// Remove deletes a file or directory tree.
func (c *Clone) Remove(rel string) {
	c.env.t.Helper()
	if err := os.RemoveAll(c.Path(rel)); err != nil {
		c.env.t.Fatal(err)
	}
}

// CommitAll stages everything and commits with msg (plain git, not synk).
func (c *Clone) CommitAll(msg string) {
	c.env.t.Helper()
	c.Git("add", "-A")
	c.Git("commit", "-q", "-m", msg)
}

// Head returns the commit id of HEAD.
func (c *Clone) Head() string {
	c.env.t.Helper()
	return strings.TrimSpace(c.Git("rev-parse", "HEAD"))
}

// TryGit runs a git command in the clone and returns output and error (no test failure).
func (c *Clone) TryGit(args ...string) (string, error) {
	return c.env.Git.Run(context.Background(), c.Dir, args...)
}
