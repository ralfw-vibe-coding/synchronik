package testenv

import "testing"

// The harness itself must work: what A pushes with plain git, B can pull.
func TestHarness_TwoClonesShareARemote(t *testing.T) {
	env := New(t)
	a := env.Clone("anna")
	b := env.Clone("bernd")

	a.Write("Projekte/Angebot.txt", "Preis: 100\n")
	a.CommitAll("first")
	a.Git("push", "-q", "origin", "main")

	b.Git("pull", "-q", "origin", "main")
	if got := b.Read("Projekte/Angebot.txt"); got != "Preis: 100\n" {
		t.Fatalf("bernd sees %q", got)
	}
	if a.Head() != b.Head() {
		t.Fatal("heads differ after pull")
	}
}

func TestHarness_IsolatedFromGlobalConfig(t *testing.T) {
	env := New(t)
	a := env.Clone("anna")
	if got := a.Git("config", "--global", "--get", "init.defaultBranch"); got != "main\n" {
		t.Fatalf("expected private global config, got %q", got)
	}
}
