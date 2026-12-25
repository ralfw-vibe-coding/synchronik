package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"synchronik/internal/plan"
	"synchronik/internal/state"
	"synchronik/internal/testenv"
)

// world is a test setup: a bare "server" and users that run synk.
type world struct {
	t   *testing.T
	env *testenv.Env
	eng Engine
}

// newWorld creates a server repository that was already set up by synk: it holds the
// .gitattributes with the LFS rules, so clones start without changes of their own.
func newWorld(t *testing.T) *world {
	w := newEmptyWorld(t)
	seed := w.env.Clone("seed")
	seed.Write(".gitattributes", plan.UpsertManagedBlock("", plan.AttributesBlock()))
	seed.Git("add", ".gitattributes")
	seed.Git("commit", "-q", "-m", "set up")
	seed.Git("push", "-q", "origin", "HEAD:main")
	return w
}

// newEmptyWorld creates a server repository without any commit.
func newEmptyWorld(t *testing.T) *world {
	env := testenv.New(t)
	eng := New(env.Git, "test")
	eng.Host = "testhost"
	return &world{t: t, env: env, eng: eng}
}

// add runs "synk add" for a user and returns the clone.
func (w *world) add(user string) *testenv.Clone {
	w.t.Helper()
	_, err := w.eng.Add(context.Background(), AddOptions{
		Remote: w.env.Remote, Dir: w.env.Dir(user), Profile: "default",
		UserName: user, UserEmail: user + "@example.test",
	})
	if err != nil {
		w.t.Fatalf("add %s: %v", user, err)
	}
	c := w.env.Attach(user)
	c.Git("config", "synk.quietTime", "0") // scenario tests do not wait; A8 tests set their own
	return c
}

// sync runs one pass and checks the expected status.
func (w *world) sync(c *testenv.Clone, wantStatus string) state.Result {
	w.t.Helper()
	r := w.eng.Sync(context.Background(), c.Dir)
	if r.Status != wantStatus {
		w.t.Fatalf("sync %s: status %q, want %q; messages %+v", c.User, r.Status, wantStatus, r.Messages)
	}
	return r
}

func hasMessage(r state.Result, code, path string) bool {
	for _, m := range r.Messages {
		if m.Code == code && (path == "" || m.Path == path) {
			return true
		}
	}
	return false
}

func lastMessage(c *testenv.Clone) string { return c.Git("log", "-1", "--format=%B") }

func commitCount(c *testenv.Clone) int {
	return strings.Count(c.Git("log", "--oneline"), "\n")
}

func TestAdd_PreparesRepository(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	for _, kv := range [][2]string{
		{"core.autocrlf", "false"}, {"core.precomposeunicode", "true"}, {"core.quotepath", "false"},
		{"synk.branch", "main"}, {"synk.profile", "default"}, {"user.name", "anna"},
	} {
		if got := strings.TrimSpace(a.Git("config", "--get", kv[0])); got != kv[1] {
			t.Errorf("%s = %q, want %q", kv[0], got, kv[1])
		}
	}
	excl, err := os.ReadFile(filepath.Join(a.Dir, ".git", "info", "exclude"))
	if err != nil || !strings.Contains(string(excl), plan.ExcludeBlock()) {
		t.Errorf("exclude block missing: %v", err)
	}
	if _, err := w.eng.Add(context.Background(), AddOptions{Remote: w.env.Remote, Dir: a.Dir}); err == nil {
		t.Error("adding into a non-empty folder must fail")
	}
}

// A1: a new file of A arrives at B.
func TestA1_NewFileArrivesAtOtherUser(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")

	a.Write("Projekte/Angebot.txt", "Preis: 100\n")
	w.sync(a, state.Synced)
	if msg := lastMessage(a); !strings.HasPrefix(msg, "synk: 1 added\n\nSynk-Kind: changes\n") || !strings.Contains(msg, "Synk-Host: testhost") {
		t.Errorf("commit message:\n%s", msg)
	}

	w.sync(b, state.Synced)
	if got := b.Read("Projekte/Angebot.txt"); got != "Preis: 100\n" {
		t.Fatalf("bernd sees %q", got)
	}

	// Nothing to do: a second pass changes nothing (idempotent, L5).
	head := b.Head()
	w.sync(b, state.Synced)
	if b.Head() != head {
		t.Error("idle pass created a commit")
	}
}

// A2: A and B change different files at the same time.
func TestA2_DifferentFilesConcurrently(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("a.txt", "a1\n")
	a.Write("b.txt", "b1\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	a.Write("a.txt", "a2\n")
	b.Write("b.txt", "b2\n")
	b.Write("neu von bernd.md", "hallo\n")
	w.sync(a, state.Synced) // pushes first
	w.sync(b, state.Synced) // must merge
	w.sync(a, state.Synced) // fast-forward

	for _, c := range []*testenv.Clone{a, b} {
		if c.Read("a.txt") != "a2\n" || c.Read("b.txt") != "b2\n" || c.Read("neu von bernd.md") != "hallo\n" {
			t.Errorf("%s: wrong content", c.User)
		}
	}
	if a.Head() != b.Head() {
		t.Error("heads differ")
	}
	if !strings.Contains(b.Git("log", "-1", "--format=%B"), "Synk-Kind: merge") {
		t.Errorf("expected merge commit, got:\n%s", lastMessage(b))
	}
}

// A2 variant: both start on an empty server with their own first files.
func TestA2_FirstFilesOnEmptyServer(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("von-anna.txt", "a\n")
	b.Write("von-bernd.txt", "b\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)
	w.sync(a, state.Synced)
	for _, c := range []*testenv.Clone{a, b} {
		if !c.Exists("von-anna.txt") || !c.Exists("von-bernd.txt") {
			t.Errorf("%s misses a file", c.User)
		}
	}
}

// A7 (sync part): a file with a forbidden name is held back, everything else is synced.
func TestA7_ForbiddenNameIsHeldBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("cannot create such a file on Windows")
	}
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("Angebot: Müller.docx", "x")
	a.Write("ok.txt", "ok\n")
	r := w.sync(a, state.Problem)
	if !hasMessage(r, "forbidden_char", "Angebot: Müller.docx") {
		t.Errorf("messages: %+v", r.Messages)
	}
	w.sync(b, state.Synced)
	if !b.Exists("ok.txt") || b.Exists("Angebot: Müller.docx") {
		t.Error("wrong files at bernd")
	}
	if !a.Exists("Angebot: Müller.docx") {
		t.Error("held-back file must stay untouched at anna")
	}
}

// A10: no server for a while; work continues locally and is synced later.
func TestA10_OfflineAndBack(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("a.txt", "1\n")
	w.sync(a, state.Synced)

	offline := w.env.Remote + ".offline"
	if err := os.Rename(w.env.Remote, offline); err != nil {
		t.Fatal(err)
	}
	a.Write("a.txt", "2\n")
	a.Write("offline.txt", "geschrieben ohne Netz\n")
	r := w.sync(a, state.Offline)
	if !hasMessage(r, MsgServerUnreachable, "") {
		t.Errorf("messages: %+v", r.Messages)
	}
	if st := a.Git("status", "--porcelain"); st != "" {
		t.Errorf("changes must be committed locally while offline, status:\n%s", st)
	}

	if err := os.Rename(offline, w.env.Remote); err != nil {
		t.Fatal(err)
	}
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)
	if b.Read("a.txt") != "2\n" || !b.Exists("offline.txt") {
		t.Error("offline work did not arrive")
	}
}

// A11: a pass interrupted at various points is completed by the next pass.
func TestA11_InterruptedPassIsCompleted(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("a.txt", "1\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	// Crash after commit, before push; lock file left behind by a dead process.
	a.Write("a.txt", "2\n")
	a.CommitAll("committed but not pushed")
	host, _ := os.Hostname()
	lock, _ := json.Marshal(map[string]any{"pid": 999999, "host": host})
	if err := os.WriteFile(filepath.Join(a.Dir, ".git", "synk", "lock"), lock, 0o644); err != nil {
		t.Fatal(err)
	}
	w.sync(a, state.Synced)

	// Crash after fetch into the private ref, before integrating.
	b.Git("fetch", "-q", "origin", "+refs/heads/main:refs/synk/incoming/main")
	w.sync(b, state.Synced)
	if b.Read("a.txt") != "2\n" {
		t.Error("bernd did not get the change")
	}
}

// A13: the server history was rewritten; synk stops and keeps local data.
func TestA13_RewrittenHistoryHalts(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("geheim.txt", "personenbezogen\n")
	w.sync(a, state.Synced)
	a.Write("b.txt", "2\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	// An admin rewrites history with plain git (e.g. GDPR removal) and force-pushes.
	admin := w.env.Clone("admin")
	admin.Git("checkout", "-q", "--orphan", "rewritten")
	admin.Git("rm", "-q", "--cached", "geheim.txt")
	admin.Remove("geheim.txt")
	admin.CommitAll("rewritten without geheim.txt")
	admin.Git("push", "-q", "--force", "origin", "rewritten:main")

	b.Write("b-lokal.txt", "lokale Arbeit\n")
	w.sync(b, state.HistoryRewritten)
	w.sync(b, state.HistoryRewritten) // stays halted
	if !b.Exists("b-lokal.txt") || !b.Exists("geheim.txt") {
		t.Error("local data must be untouched")
	}
	if out, _ := b.TryGit("ls-remote", "origin", "refs/heads/main"); !strings.HasPrefix(out, admin.Head()) {
		t.Error("synk must not have pushed old history back")
	}
}

// A15: a file name with an umlaut in decomposed form (old macOS style) arrives in NFC.
func TestA15_UmlautNamesAreNormalized(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("decomposed names only arise on macOS")
	}
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("Mu\u0308ller.txt", "x\n") // NFD
	w.sync(a, state.Synced)
	if got := tracked(a); got != "Müller.txt\n" {
		t.Errorf("anna tracks %q, want NFC", got)
	}
	w.sync(b, state.Synced)
	if got := tracked(b); got != "Müller.txt\n" {
		t.Errorf("bernd tracks %q", got)
	}
}

// A20: a commit made by another tool (e.g. an AI agent) is synchronized unchanged.
func TestA20_ForeignCommitIsSyncedUnchanged(t *testing.T) {
	w := newWorld(t)
	a, b := w.add("anna"), w.add("bernd")
	a.Write("x.md", "1\n")
	w.sync(a, state.Synced)
	w.sync(b, state.Synced)

	a.Write("x.md", "2\n")
	a.CommitAll("agent: summarize meeting notes")
	before := commitCount(a)
	w.sync(a, state.Synced)
	if commitCount(a) != before {
		t.Error("synk added a commit for already committed work")
	}
	w.sync(b, state.Synced)
	if !strings.HasPrefix(lastMessage(b), "agent: summarize meeting notes") {
		t.Errorf("bernd's last commit: %q", lastMessage(b))
	}
}

// A21: a git operation of another tool is in progress; synk waits.
func TestA21_ForeignGitOperationWaits(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	lock := filepath.Join(a.Dir, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.Write("x.txt", "x\n")
	r := w.sync(a, state.Busy)
	if !hasMessage(r, MsgForeignOperation, "") {
		t.Errorf("messages %+v", r.Messages)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Error("foreign lock must not be removed")
	}
	os.Remove(lock)
	w.sync(a, state.Synced)
}

// A22: another branch is checked out; synk pauses and commits nothing.
func TestA22_OtherBranchPauses(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	a.Write("x.txt", "x\n")
	w.sync(a, state.Synced)
	a.Git("switch", "-q", "-c", "ki/experiment")
	a.Write("y.txt", "y\n")
	before := commitCount(a)
	r := w.sync(a, state.Paused)
	if !hasMessage(r, MsgNotOnSyncBranch, "") || commitCount(a) != before {
		t.Errorf("messages %+v", r.Messages)
	}
}
