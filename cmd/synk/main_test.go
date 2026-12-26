package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"synchronik/internal/testenv"
)

func TestVersionCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run(context.Background(), []string{"version"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "synk ") || !strings.Contains(out.String(), "(ok)") {
		t.Fatalf("unexpected output: %q", out.String())
	}
}

func TestUnknownCommand(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(context.Background(), []string{"bogus"}, &out, &errOut); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), `unknown command "bogus"`) {
		t.Fatalf("stderr: %q", errOut.String())
	}
}

// TestAddAndSync drives the CLI end to end against a local bare "server".
func TestAddAndSync(t *testing.T) {
	env := testenv.New(t)
	for _, kv := range env.Git.Env {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	t.Setenv("SYNK_HOME", filepath.Join(env.Root, "synk-home"))
	ctx := context.Background()

	for _, u := range []string{"anna", "bernd"} {
		var out, errOut bytes.Buffer
		args := []string{"--profile", u, "add", "--user-name", u, "--user-email", u + "@example.test", env.Remote, env.Dir(u)}
		if code := run(ctx, args, &out, &errOut); code != 0 {
			t.Fatalf("add %s: exit %d: %s", u, code, errOut.String())
		}
	}
	for _, u := range []string{"anna", "bernd"} {
		env.Attach(u).Git("config", "synk.quietTime", "0")
	}
	env.Attach("anna").Write("hallo.txt", "hallo\n")

	var out, errOut bytes.Buffer
	if code := run(ctx, []string{"--profile", "anna", "sync"}, &out, &errOut); code != 0 {
		t.Fatalf("sync anna: exit %d: %s%s", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), ": synced (") {
		t.Errorf("output: %q", out.String())
	}
	out.Reset()
	if code := run(ctx, []string{"sync", env.Dir("bernd")}, &out, &errOut); code != 0 {
		t.Fatalf("sync bernd: exit %d: %s%s", code, out.String(), errOut.String())
	}
	if got := env.Attach("bernd").Read("hallo.txt"); got != "hallo\n" {
		t.Errorf("bernd has %q", got)
	}

	// A conflict, listed by "synk conflicts".
	env.Attach("anna").Write("hallo.txt", "anna\n")
	env.Attach("bernd").Write("hallo.txt", "bernd\n")
	run(ctx, []string{"--profile", "anna", "sync"}, &out, &errOut)
	out.Reset()
	if code := run(ctx, []string{"--profile", "bernd", "sync"}, &out, &errOut); code != 1 || !strings.Contains(out.String(), ": conflict (") ||
		!strings.Contains(out.String(), "conflict_copy_created: hallo.txt: hallo (conflict ") {
		t.Errorf("sync with conflict: exit %d, output %q", code, out.String())
	}
	out.Reset()
	if code := run(ctx, []string{"--profile", "bernd", "conflicts"}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "1 open conflicted copy\n  hallo.txt\n    hallo (conflict ") {
		t.Errorf("conflicts: exit %d, output %q", code, out.String())
	}

	// Deletions: below the threshold they go through; with threshold 1 they are held.
	a := env.Attach("anna")
	a.Git("config", "synk.deleteThreshold", "1")
	a.Remove("hallo.txt")
	run(ctx, []string{"--profile", "anna", "sync"}, &out, &errOut)
	out.Reset()
	if code := run(ctx, []string{"--profile", "anna", "deletions"}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "1 pending deletion\n  hallo.txt\n") {
		t.Errorf("deletions: exit %d, output %q", code, out.String())
	}
	out.Reset()
	if code := run(ctx, []string{"--profile", "anna", "deletions", "--revert"}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "1 file restored") || !a.Exists("hallo.txt") {
		t.Errorf("deletions --revert: exit %d, output %q", code, out.String())
	}
	a.Remove("hallo.txt")
	out.Reset()
	if code := run(ctx, []string{"--profile", "anna", "deletions", "--confirm"}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "1 deletion confirmed") {
		t.Errorf("deletions --confirm: exit %d, output %q", code, out.String())
	}

	// A profile without folders is an error.
	if code := run(ctx, []string{"--profile", "empty", "sync"}, &out, &errOut); code != 1 {
		t.Errorf("empty profile: exit %d", code)
	}
}

// syncBuffer is a bytes.Buffer safe for the concurrent writes of a running watch.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func TestWatchStatusPauseRemove(t *testing.T) {
	env := testenv.New(t)
	for _, kv := range env.Git.Env {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	t.Setenv("SYNK_HOME", filepath.Join(env.Root, "synk-home"))
	ctx := context.Background()
	var out, errOut bytes.Buffer
	if code := run(ctx, []string{"--profile", "anna", "add", env.Remote, env.Dir("anna")}, &out, &errOut); code != 0 {
		t.Fatalf("add: %s", errOut.String())
	}
	anna := env.Attach("anna")
	anna.Git("config", "synk.quietTime", "0")

	// watch runs a first pass right away and reports it.
	wctx, stop := context.WithCancel(ctx)
	var wout, werr syncBuffer
	done := make(chan int)
	go func() { done <- run(wctx, []string{"--profile", "anna", "watch"}, &wout, &werr) }()
	deadline := time.Now().Add(20 * time.Second)
	for !strings.Contains(wout.String(), ": synced (") {
		if time.Now().After(deadline) {
			t.Fatalf("watch did not report a pass:\n%s%s", wout.String(), werr.String())
		}
		time.Sleep(100 * time.Millisecond)
	}

	out.Reset()
	if code := run(ctx, []string{"--profile", "anna", "watch"}, &out, &errOut); code != 1 {
		t.Errorf("second watch for the same profile: exit %d", code)
	}

	out.Reset()
	if code := run(ctx, []string{"--profile", "anna", "status", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("status: %s", errOut.String())
	}
	var st statusOutput
	if err := json.Unmarshal(out.Bytes(), &st); err != nil || !st.Watching || len(st.Repos) != 1 || st.Repos[0].Status != "synced" {
		t.Errorf("status --json while watching: %v %s", err, out.String())
	}

	stop()
	if code := <-done; code != 0 || !strings.Contains(wout.String(), "stopped") {
		t.Errorf("watch exit %d:\n%s", code, wout.String())
	}

	out.Reset()
	run(ctx, []string{"--profile", "anna", "pause"}, &out, &errOut)
	out.Reset()
	run(ctx, []string{"--profile", "anna", "status"}, &out, &errOut)
	if !strings.Contains(out.String(), "not running") || !strings.Contains(out.String(), ": paused") {
		t.Errorf("status after pause:\n%s", out.String())
	}
	run(ctx, []string{"--profile", "anna", "resume"}, &out, &errOut)

	out.Reset()
	if code := run(ctx, []string{"--profile", "anna", "remove", env.Dir("anna")}, &out, &errOut); code != 0 {
		t.Fatalf("remove: %s", errOut.String())
	}
	if !anna.Exists(".gitattributes") {
		t.Error("remove touched the files")
	}
	if code := run(ctx, []string{"--profile", "anna", "status"}, &out, &errOut); code != 1 {
		t.Errorf("status of an empty profile: exit %d", code)
	}
}

func TestPendingAndPush(t *testing.T) {
	env := testenv.New(t)
	for _, kv := range env.Git.Env {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	t.Setenv("SYNK_HOME", filepath.Join(env.Root, "synk-home"))
	ctx := context.Background()
	var out, errOut bytes.Buffer
	if code := run(ctx, []string{"add", env.Remote, env.Dir("anna")}, &out, &errOut); code != 0 {
		t.Fatalf("add: %s", errOut.String())
	}
	anna := env.Attach("anna")
	anna.Git("config", "synk.quietTime", "1h")
	anna.Write("Bericht.docx", "fertig")
	anna.Write("Entwurf.md", "noch nicht")

	out.Reset()
	run(ctx, []string{"pending"}, &out, &errOut)
	if !strings.Contains(out.String(), "waiting   Bericht.docx (sent at ") || !strings.Contains(out.String(), "waiting   Entwurf.md") {
		t.Fatalf("pending:\n%s", out.String())
	}

	out.Reset()
	if code := run(ctx, []string{"push", anna.Path("Bericht.docx")}, &out, &errOut); code != 0 {
		t.Fatalf("push: exit %d\n%s%s", code, out.String(), errOut.String())
	}
	out.Reset()
	run(ctx, []string{"pending", "--json"}, &out, &errOut)
	if strings.Contains(out.String(), "Bericht.docx") || !strings.Contains(out.String(), `"state": "waiting"`) {
		t.Errorf("pending after push:\n%s", out.String())
	}

	out.Reset()
	if code := run(ctx, []string{"push"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), ": synced (") {
		t.Fatalf("push all: exit %d\n%s%s", code, out.String(), errOut.String())
	}
	out.Reset()
	run(ctx, []string{"pending"}, &out, &errOut)
	if !strings.Contains(out.String(), "nothing pending") {
		t.Errorf("pending at the end:\n%s", out.String())
	}
	if code := run(ctx, []string{"push", env.Root}, &out, &errOut); code != 1 {
		t.Errorf("push outside any folder: exit %d", code)
	}

	// The activity shows both sends, newest first.
	out.Reset()
	if code := run(ctx, []string{"log", "--limit", "2"}, &out, &errOut); code != 0 ||
		!strings.Contains(out.String(), "added    Entwurf.md") || !strings.Contains(out.String(), "added    Bericht.docx") ||
		strings.Index(out.String(), "Entwurf.md") > strings.Index(out.String(), "Bericht.docx") {
		t.Errorf("log: exit %d\n%s%s", code, out.String(), errOut.String())
	}
	out.Reset()
	run(ctx, []string{"log", "--json", "--since", "2000-01-01"}, &out, &errOut)
	var entries []struct {
		Kind   string `json:"kind"`
		Pushed bool   `json:"pushed"`
		Files  []struct {
			Change, Path string
		} `json:"files"`
	}
	if err := json.Unmarshal(out.Bytes(), &entries); err != nil || len(entries) < 2 || !entries[0].Pushed || entries[0].Kind != "changes" {
		t.Errorf("log --json: %v\n%s", err, out.String())
	}
}
