package config

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadAddRepo(t *testing.T) {
	dir, err := ProfileDir(t.TempDir(), "peter")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(dir)
	if err != nil || len(c.Repos) != 0 {
		t.Fatalf("empty load: %+v %v", c, err)
	}
	c.AddRepo(Repo{Path: "/repos/a-klon1", Remote: "https://x/a.git"})
	c.AddRepo(Repo{Path: "/repos/a-klon1", Remote: "https://x/a2.git"}) // same path: update
	c.AddRepo(Repo{Path: "/repos/b", Remote: "https://x/b.git"})
	if err := Save(dir, c); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || len(got.Repos) != 2 || got.Repos[0].Remote != "https://x/a2.git" {
		t.Fatalf("got %+v %v", got, err)
	}
	if filepath.Base(dir) != "peter" {
		t.Fatalf("profile dir %s", dir)
	}
}

func TestProfileDir_RejectsBadNames(t *testing.T) {
	for _, n := range []string{"", "../x", "a/b", ".hidden"} {
		if _, err := ProfileDir("/base", n); err == nil {
			t.Errorf("profile %q accepted", n)
		}
	}
}
