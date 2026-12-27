package plan

import (
	"reflect"
	"testing"
	"time"
)

func TestParseMergeTreeZ(t *testing.T) {
	out := "abc123\x00" +
		"100644 o1 1\tcontent.txt\x00100644 o2 2\tcontent.txt\x00100644 o3 3\tcontent.txt\x00" +
		"100644 o4 2\tdir file~main\x00\x00"
	tree, entries, err := ParseMergeTreeZ(out)
	if err != nil || tree != "abc123" || len(entries) != 4 {
		t.Fatalf("tree %q entries %v err %v", tree, entries, err)
	}
	if entries[3] != (Entry{Mode: "100644", OID: "o4", Stage: 2, Path: "dir file~main"}) {
		t.Errorf("entry: %+v", entries[3])
	}
	if tree, entries, _ := ParseMergeTreeZ("abc\n"); tree != "abc" || entries != nil {
		t.Errorf("clean merge: %q %v", tree, entries)
	}
}

func TestResolveConflicts(t *testing.T) {
	e := func(stage int, oid, p string) Entry { return Entry{"100644", oid, stage, p} }
	entries := []Entry{
		e(1, "b", "both.txt"), e(2, "L", "both.txt"), e(3, "R", "both.txt"),
		e(1, "b", "remote-deleted.txt"), e(2, "L2", "remote-deleted.txt"),
		e(1, "b", "local-deleted.txt"), e(3, "R2", "local-deleted.txt"),
		e(1, "b", "x~main"), e(2, "L3", "x~main"),
		e(2, "same", "same.txt"), e(3, "same", "same.txt"),
	}
	local := map[string]bool{"both.txt": true, "remote-deleted.txt": true, "x": true, "same.txt": true}
	remote := map[string]bool{"both.txt": true, "local-deleted.txt": true, "x/inner": true, "same.txt": true}
	r := ResolveConflicts(entries, func(p string) bool { return local[p] }, func(p string) bool { return remote[p] })

	wantPlace := []Placement{
		{"both.txt", Blob{"100644", "R"}},
		{"local-deleted.txt", Blob{"100644", "R2"}},
		{"remote-deleted.txt", Blob{"100644", "L2"}},
		{"same.txt", Blob{"100644", "same"}},
	}
	wantCopies := []Copy{
		{Orig: "both.txt", Side: Local, Blob: Blob{"100644", "L"}, Cause: CauseConcurrentEdit},
		{Orig: "x", Side: Local, Blob: Blob{"100644", "L3"}, Cause: CauseFileVsFolder},
	}
	if !reflect.DeepEqual(r.Place, wantPlace) {
		t.Errorf("place:\n%v\nwant\n%v", r.Place, wantPlace)
	}
	if !reflect.DeepEqual(r.Copies, wantCopies) {
		t.Errorf("copies:\n%v\nwant\n%v", r.Copies, wantCopies)
	}
	if !reflect.DeepEqual(r.Kept, []string{"local-deleted.txt", "remote-deleted.txt"}) {
		t.Errorf("kept: %v", r.Kept)
	}
	if len(r.Remove) != 5 {
		t.Errorf("remove: %v", r.Remove)
	}
}

func TestCaseCollisionMoves(t *testing.T) {
	remote := map[string]bool{"Angebot.docx": true, "Fotos/a.jpg": true}
	moves, dirs := CaseCollisionMoves(
		[]string{"Angebot.docx", "angebot.docx", "Fotos/a.jpg", "fotos/b.jpg", "ok.txt"},
		func(p string) bool { return remote[p] })
	if !reflect.DeepEqual(moves, []string{"angebot.docx"}) {
		t.Errorf("moves: %v", moves)
	}
	if len(dirs) != 1 {
		t.Errorf("dir groups: %v", dirs)
	}
}

func TestConflictCopyName(t *testing.T) {
	ts := time.Date(2026, 12, 24, 21, 20, 32, 0, time.Local)
	cases := []struct {
		orig, user string
		n          int
		want       string
	}{
		{"abc.docx", "bernd", 1, "abc (conflict 2026-12-24 21-20-32 bernd).docx"},
		{"Projekte/Angebot Müller.v2.xlsx", "anna", 1, "Projekte/Angebot Müller.v2 (conflict 2026-12-24 21-20-32 anna).xlsx"},
		{"Makefile", "anna", 2, "Makefile (conflict 2026-12-24 21-20-32 anna 2)"},
		{".env", "anna", 1, ".env (conflict 2026-12-24 21-20-32 anna)"},
		{"a.txt", "Anna (Büro): X/Y", 1, "a (conflict 2026-12-24 21-20-32 Anna _Büro__ X_Y).txt"},
	}
	for _, c := range cases {
		got := ConflictCopyName(c.orig, ts, c.user, c.n)
		if got != c.want {
			t.Errorf("ConflictCopyName(%q) = %q, want %q", c.orig, got, c.want)
		}
		orig, ok := ConflictCopyOrig(got)
		if !ok || orig != c.orig {
			t.Errorf("ConflictCopyOrig(%q) = %q, %v; want %q", got, orig, ok, c.orig)
		}
	}
	for _, p := range []string{"abc.docx", "notes (conflict).md", "x (conflict 2026-12-24).txt"} {
		if _, ok := ConflictCopyOrig(p); ok {
			t.Errorf("%q is not a conflict copy", p)
		}
	}
}

func TestOpenConflicts(t *testing.T) {
	got := OpenConflicts([]string{
		"a.txt",
		"a (conflict 2026-12-24 21-20-32 bernd).txt",
		"a (conflict 2026-12-24 20-00-00 carla).txt",
		"d/b (conflict 2026-12-24 21-20-32 anna 2)",
	})
	want := map[string][]string{
		"a.txt": {"a (conflict 2026-12-24 20-00-00 carla).txt", "a (conflict 2026-12-24 21-20-32 bernd).txt"},
		"d/b":   {"d/b (conflict 2026-12-24 21-20-32 anna 2)"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestConflictCopyVersion(t *testing.T) {
	at, user, ok := ConflictCopyVersion("Ordner/abc (conflict 2026-12-24 21-20-32 bernd 2).docx")
	want := time.Date(2026, 12, 24, 21, 20, 32, 0, time.Local)
	if !ok || !at.Equal(want) || user != "bernd" {
		t.Errorf("got %v %q %v", at, user, ok)
	}
	if _, user, _ := ConflictCopyVersion("abc (conflict 2026-12-24 21-20-32 Anna Berger).txt"); user != "Anna Berger" {
		t.Errorf("user %q", user)
	}
	if _, _, ok := ConflictCopyVersion("abc.docx"); ok {
		t.Error("plain name parsed as copy")
	}
}

func TestKeptVersionName(t *testing.T) {
	got := KeptVersionName("Ordner/abc (conflict 2026-12-24 21-20-32 bernd).docx")
	if got != "Ordner/abc (version 2026-12-24 21-20-32 bernd).docx" {
		t.Errorf("got %q", got)
	}
	if _, ok := ConflictCopyOrig(got); ok {
		t.Error("kept version still counts as conflict")
	}
}

func TestOldestFirst(t *testing.T) {
	got := OldestFirst([]string{
		"a (conflict 2026-12-24 22-00-00 x).txt",
		"a (conflict 2026-12-24 09-00-00 y).txt",
	})
	if got[0] != "a (conflict 2026-12-24 09-00-00 y).txt" {
		t.Errorf("got %v", got)
	}
}
