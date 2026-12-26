package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"synchronik/internal/state"
	"synchronik/internal/testenv"
)

// addReadOnly runs "synk add" for an account that may only read (F14).
func (w *world) addReadOnly(user string) *testenv.Clone {
	w.t.Helper()
	_, err := w.eng.Add(context.Background(), AddOptions{
		Remote: w.env.Remote, Dir: w.env.Dir(user), Profile: "default",
		UserName: user, UserEmail: user + "@example.test", ReadOnly: true,
	})
	if err != nil {
		w.t.Fatalf("add %s: %v", user, err)
	}
	c := w.env.Attach(user)
	c.Git("config", "synk.quietTime", "0")
	return c
}

// F14/A12: a read-only member receives everything, but synk never commits or pushes there.
func TestA12_ReadOnlyFolderReceivesButNeverSends(t *testing.T) {
	w := newWorld(t)
	a := w.add("anna")
	d := w.addReadOnly("dwalin")
	if got := d.Git("config", "synk.readOnly"); got != "true\n" {
		t.Fatalf("synk.readOnly = %q", got)
	}
	serverHead := func() string {
		out, _ := w.env.Git.Run(context.Background(), w.env.Remote, "rev-parse", "main")
		return strings.TrimSpace(out)
	}

	a.Write("plan.txt", "v1\n")
	w.sync(a, state.Synced)
	w.sync(d, state.Synced)
	if d.Read("plan.txt") != "v1\n" {
		t.Fatal("dwalin did not receive plan.txt")
	}

	// Local changes stay in the folder and are reported; nothing is committed.
	head := d.Head()
	d.Write("plan.txt", "dwalin\n")
	d.Write("neu.txt", "neu\n")
	r := w.sync(d, state.Synced) // a note, not a problem: everything still arrives
	if !hasMessage(r, MsgReadOnlyLocalChanges, "") || d.Head() != head {
		t.Fatalf("messages %+v, head moved: %v", r.Messages, d.Head() != head)
	}

	// Changes from others still arrive; dwalin's edited file is kept, the rest updates.
	a.Write("other.txt", "x\n")
	w.sync(a, state.Synced)
	w.sync(d, state.Synced)
	if d.Read("other.txt") != "x\n" || d.Read("plan.txt") != "dwalin\n" {
		t.Fatalf("other.txt / plan.txt not as expected")
	}

	// Commits made by hand are neither merged nor pushed.
	d.Remove("neu.txt")
	d.Git("checkout", "--", "plan.txt")
	before := serverHead()
	d.Write("hand.txt", "hand\n")
	d.CommitAll("by hand")
	r = w.sync(d, state.Problem)
	if !hasMessage(r, MsgReadOnlyLocalCommits, "") || serverHead() != before {
		t.Fatalf("messages %+v, server moved: %v", r.Messages, serverHead() != before)
	}
}

// A read-only member does not add .gitattributes; a writing member commits and pushes it
// right away, so several new members do not all commit it in their first pass.
func TestAdd_AttributesOnlyFromWritingMembers(t *testing.T) {
	w := newEmptyWorld(t)
	d := w.addReadOnly("dwalin")
	if d.Exists(".gitattributes") {
		t.Fatal("read-only clone wrote .gitattributes")
	}
	a := w.add("anna")
	if out, _ := w.env.Git.Run(context.Background(), w.env.Remote, "ls-tree", "--name-only", "main"); out != ".gitattributes\n" {
		t.Fatalf("server tree after add: %q", out)
	}
	if st := a.Git("status", "--porcelain"); st != "" {
		t.Fatalf("anna has local changes after add: %q", st)
	}
	b := w.add("bernd")
	if b.Head() != a.Head() {
		t.Fatal("bernd committed .gitattributes again")
	}
	w.sync(a, state.Synced)
	w.sync(d, state.Synced)
	if !d.Exists(".gitattributes") {
		t.Fatal("dwalin did not receive .gitattributes")
	}
}

// A push the server refuses for lack of rights is a problem for the user, not "offline",
// and is not retried as if someone had been faster.
func TestPushDenied_IsAProblemNotOffline(t *testing.T) {
	w := newWorld(t)
	b := w.add("balin")
	hook := filepath.Join(w.env.Remote, "hooks", "pre-receive")
	script := "#!/bin/sh\necho 'GitLab: You are not allowed to push code to protected branches on this project.' >&2\nexit 1\n"
	if err := os.WriteFile(hook, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	b.Write("x.txt", "x\n")
	r := w.sync(b, state.Problem)
	if !hasMessage(r, MsgPushDenied, "") {
		t.Fatalf("messages %+v", r.Messages)
	}
}

// In a read-only folder, local changes are never "waiting" or "ready" (nothing to send),
// and the status says the folder is read-only, so the GUI can disable sending.
func TestF14_ReadOnlyPendingIsBlocked(t *testing.T) {
	w := newWorld(t)
	w.add("anna")
	d := w.addReadOnly("dwalin")
	d.Git("config", "synk.quietTime", "1h")
	d.Write("notiz.txt", "dwalin\n")
	files, err := w.eng.Pending(context.Background(), d.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].State != PendingBlocked || files[0].Reason != MsgReadOnlyLocalChanges || !files[0].ReadyAt.IsZero() {
		t.Errorf("pending %+v", files)
	}
	if r := w.eng.Status(context.Background(), d.Dir); !r.ReadOnly {
		t.Error("status does not say read-only")
	}
	if r := w.eng.Status(context.Background(), w.env.Dir("anna")); r.ReadOnly {
		t.Error("anna's folder reported read-only")
	}
}
