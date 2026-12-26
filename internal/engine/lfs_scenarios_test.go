package engine

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"synchronik/internal/plan"
	"synchronik/internal/state"
	"synchronik/internal/testenv"
)

const lfsPointerPrefix = "version https://git-lfs.github.com/spec/v1"

// lfsObjects counts the LFS versions stored in a clone.
func lfsObjects(t *testing.T, c *testenv.Clone) int {
	t.Helper()
	n := 0
	_ = filepath.WalkDir(filepath.Join(c.Dir, ".git", "lfs", "objects"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

// missingObjects counts objects a partial clone has not downloaded (without fetching them).
func missingObjects(c *testenv.Clone) int {
	out := c.Git("rev-list", "--objects", "--all", "--missing=print")
	n := 0
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "?") {
			n++
		}
	}
	return n
}

// synk add sets up an empty repository: the LFS rules are written and committed,
// binary files go through LFS, text files stay in git.
func TestAdd_WritesAttributesIntoEmptyRepo(t *testing.T) {
	w := newEmptyWorld(t)
	a := w.add("anna")
	if got := a.Read(".gitattributes"); !strings.Contains(got, plan.AttributesBlock()) {
		t.Fatalf(".gitattributes:\n%s", got)
	}
	if got := a.Git("ls-files"); got != ".gitattributes\n" {
		t.Fatalf(".gitattributes not committed by add: %q", got)
	}
	png := strings.Repeat("\x89PNG bild ", 1000)
	a.Write("bild.png", png)
	a.Write("notiz.md", "text\n")
	w.sync(a, state.Synced)
	if got := a.Git("ls-files"); got != ".gitattributes\nbild.png\nnotiz.md\n" {
		t.Fatalf("tracked: %q", got)
	}
	if p := a.Git("cat-file", "-p", "HEAD:bild.png"); !strings.HasPrefix(p, lfsPointerPrefix) {
		t.Errorf("bild.png is not stored through LFS: %q", p)
	}
	if p := a.Git("cat-file", "-p", "HEAD:notiz.md"); p != "text\n" {
		t.Errorf("notiz.md should stay plain git: %q", p)
	}

	b := w.add("bernd")
	if b.Read("bild.png") != png {
		t.Errorf("bernd got the pointer, not the file")
	}
	if st := b.Git("status", "--porcelain"); st != "" {
		t.Errorf("fresh clone has changes: %q", st)
	}
	w.sync(b, state.Synced)
}

// Existing lines in .gitattributes stay; the managed block is added after them.
func TestAdd_KeepsExistingAttributes(t *testing.T) {
	w := newEmptyWorld(t)
	admin := w.env.Clone("admin")
	admin.Write(".gitattributes", "*.psd binary\n")
	admin.Git("add", ".gitattributes")
	admin.Git("commit", "-q", "-m", "attributes")
	admin.Git("push", "-q", "origin", "HEAD:main")

	a := w.add("anna")
	got := a.Read(".gitattributes")
	if !strings.HasPrefix(got, "*.psd binary\n") || !strings.Contains(got, plan.AttributesBlock()) {
		t.Fatalf(".gitattributes:\n%s", got)
	}
	w.sync(a, state.Synced)
	if a.Git("status", "--porcelain") != "" {
		t.Errorf("updated .gitattributes was not committed")
	}
}

// A14: a large file in many versions goes through LFS; locally only the current version stays.
// Clones are partial: old versions of text files are loaded only when needed.
func TestA14_LargeFileKeepsOneVersionLocally(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	for _, c := range []*testenv.Clone{a, b} {
		c.Git("config", "synk.lfsPruneInterval", "0")
	}
	var last string
	for i := 1; i <= 10; i++ {
		last = strings.Repeat(fmt.Sprintf("PDF version %d\n", i), 20000)
		a.Write("Vertrag.pdf", last)
		a.Write("notizen.txt", fmt.Sprintf("Stand %d\n", i))
		w.sync(a, state.Synced)
		w.sync(b, state.Synced)
	}
	if p := a.Git("cat-file", "-p", "HEAD:Vertrag.pdf"); !strings.HasPrefix(p, lfsPointerPrefix) {
		t.Fatalf("Vertrag.pdf is not stored through LFS")
	}
	for _, c := range []*testenv.Clone{a, b} {
		if c.Read("Vertrag.pdf") != last {
			t.Errorf("%s: wrong content", c.User)
		}
		if n := lfsObjects(t, c); n != 1 {
			t.Errorf("%s keeps %d LFS versions, want 1", c.User, n)
		}
	}

	// A new clone downloads only the current versions; history comes on demand.
	n := w.add("neu")
	if n.Git("config", "remote.origin.promisor") != "true\n" {
		t.Errorf("not a partial clone")
	}
	if m := missingObjects(n); m < 9 {
		t.Errorf("only %d objects missing locally, want the old versions of notizen.txt", m)
	}
	if lfsObjects(t, n) != 1 {
		t.Errorf("new clone has %d LFS versions, want 1", lfsObjects(t, n))
	}
	if log := n.Git("log", "-p", "--format=", "--", "notizen.txt"); !strings.Contains(log, "+Stand 1") {
		t.Errorf("old versions cannot be loaded:\n%s", log)
	}
	w.sync(n, state.Synced)
}

// F31: --full-history keeps all versions of text files locally.
func TestF31_FullHistory(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	for i := 1; i <= 3; i++ {
		a.Write("notizen.txt", fmt.Sprintf("Stand %d\n", i))
		w.sync(a, state.Synced)
	}
	if _, err := w.eng.Add(context.Background(), AddOptions{
		Remote: w.env.Remote, Dir: w.env.Dir("ki"), Profile: "default",
		UserName: "ki", UserEmail: "ki@example.test", FullHistory: true,
	}); err != nil {
		t.Fatal(err)
	}
	k := w.env.Attach("ki")
	if out, _ := k.TryGit("config", "remote.origin.promisor"); out != "" {
		t.Errorf("full-history clone is partial")
	}
	if m := missingObjects(k); m != 0 {
		t.Errorf("%d objects missing", m)
	}
}

// Concurrent changes to a binary file in LFS: the second one becomes a conflicted copy,
// and both sides get the real content, not pointer files.
func TestLFS_ConcurrentBinaryChangeGivesCopy(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	w.shared("Plan.xlsx", strings.Repeat("v1", 5000), a, b)
	anna, bernd := strings.Repeat("anna", 5000), strings.Repeat("bernd", 5000)
	a.Write("Plan.xlsx", anna)
	b.Write("Plan.xlsx", bernd)
	w.sync(a, state.Synced)
	w.sync(b, state.Conflict)
	w.sync(a, state.Conflict)
	for _, c := range []*testenv.Clone{a, b} {
		cp := copiesOf(c, "Plan.xlsx")
		if len(cp) != 1 || c.Read(cp[0]) != bernd || c.Read("Plan.xlsx") != anna {
			t.Errorf("%s: files %v", c.User, files(c))
		}
	}
}

// A clone set up before LFS support gets the filters and hooks on the next pass.
func TestLFS_OlderCloneIsUpgraded(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Git("config", "--remove-section", "filter.lfs")
	if err := os.Remove(filepath.Join(a.Dir, ".git", "hooks", "pre-push")); err != nil {
		t.Fatal(err)
	}
	a.Write("bild.png", strings.Repeat("png", 1000))
	w.sync(a, state.Synced)
	if p := a.Git("cat-file", "-p", "HEAD:bild.png"); !strings.HasPrefix(p, lfsPointerPrefix) {
		t.Errorf("bild.png is not stored through LFS")
	}
	b := w.add("bernd")
	if b.Read("bild.png") != strings.Repeat("png", 1000) {
		t.Errorf("LFS object was not uploaded")
	}
}

// Without Git LFS, synk stops instead of checking out pointer files.
func TestLFS_MissingStopsTheSync(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(gitBin), "git-lfs")); err == nil {
		t.Skip("git-lfs is next to git; cannot hide it")
	}
	w := newWorld(t)
	a := w.add("anna")
	a.Git("config", "--remove-section", "filter.lfs")
	eng := w.eng
	eng.Git.Env = append(append([]string{}, eng.Git.Env...), "PATH="+filepath.Dir(gitBin))
	r := eng.Sync(context.Background(), a.Dir)
	if r.Status != state.Error || !hasMessage(r, MsgGitLFSMissing, "") {
		t.Errorf("status %q %+v", r.Status, r.Messages)
	}
}

// Without Git LFS, add says so before cloning and leaves no half folder behind.
func TestLFS_MissingStopsTheAdd(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(gitBin), "git-lfs")); err == nil {
		t.Skip("git-lfs is next to git; cannot hide it")
	}
	w := newWorld(t)
	eng := w.eng
	eng.Git.Env = append(append([]string{}, eng.Git.Env...), "PATH="+filepath.Dir(gitBin))
	dir := filepath.Join(t.TempDir(), "neu")
	_, err = eng.Add(context.Background(), AddOptions{Remote: w.env.Remote, Dir: dir, Profile: "default"})
	if err == nil || !strings.Contains(err.Error(), "Git LFS is not installed") {
		t.Fatalf("error %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("folder left behind: %v", err)
	}
}
