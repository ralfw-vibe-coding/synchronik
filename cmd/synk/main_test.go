package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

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
