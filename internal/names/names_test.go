package names

import (
	"reflect"
	"strings"
	"testing"
)

func codes(ps []Problem) []string {
	var cs []string
	for _, p := range ps {
		cs = append(cs, p.Code)
	}
	return cs
}

func TestCheck_ValidNames(t *testing.T) {
	for _, p := range []string{
		"Angebot.docx",
		"Projekte/Müller GmbH/Angebot (conflict 2026-12-24 21-20-32 bernd).docx",
		"Ärger über Öl & Straße/notizen.md",
		".gitattributes",
		"console.log",  // "console" is not reserved, only "CON"
		"CONFIG/a.txt", // same
		"a..b.txt",
	} {
		if ps := Check(p, 30); len(ps) != 0 {
			t.Errorf("Check(%q) = %v, want no problems", p, ps)
		}
	}
}

// A7: a file name with a colon, created on a Mac, must not be committed.
func TestA7_ColonInFileName(t *testing.T) {
	ps := Check("Angebot: Müller.docx", 30)
	if !reflect.DeepEqual(codes(ps), []string{ForbiddenChar}) {
		t.Fatalf("got %v", ps)
	}
	if ps[0].Detail != ":" {
		t.Errorf("detail = %q, want \":\"", ps[0].Detail)
	}
}

func TestCheck_Problems(t *testing.T) {
	cases := []struct {
		path string
		want []string
	}{
		{`a/b?c.txt`, []string{ForbiddenChar}},
		{`Bericht "final".docx`, []string{ForbiddenChar}},
		{"tab\there.txt", []string{ForbiddenChar}},
		{"CON", []string{ReservedName}},
		{"nul.txt", []string{ReservedName}},
		{"Projekte/com1.docx", []string{ReservedName}},
		{"LPT9 .txt", []string{ReservedName}},
		{"Ordner./a.txt", []string{TrailingDotSpace}},
		{"Notiz ", []string{TrailingDotSpace}},
		{"Mu\u0308ller.txt", []string{NotNFC}}, // "ü" decomposed (NFD)
	}
	for _, c := range cases {
		if got := codes(Check(c.path, 30)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Check(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestCheck_PathTooLong(t *testing.T) {
	rootLen := 40
	ok := strings.Repeat("a", MaxPath-rootLen-1)
	if ps := Check(ok, rootLen); len(ps) != 0 {
		t.Errorf("path of exactly MaxPath: %v", ps)
	}
	if got := codes(Check(ok+"b", rootLen)); !reflect.DeepEqual(got, []string{PathTooLong}) {
		t.Errorf("path of MaxPath+1: %v", got)
	}
}

func TestCollisions(t *testing.T) {
	got := Collisions([]string{
		"Angebot.docx",
		"angebot.docx",
		"Projekte/a.txt",
		"projekte/b.txt",
		"unique.txt",
	})
	want := [][]string{
		{"Angebot.docx", "angebot.docx"},
		{"Projekte", "projekte"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A15 (logic part): the same umlaut name in NFC (Windows) and NFD (old Mac) is one file.
func TestA15_UmlautNormalizationCollides(t *testing.T) {
	nfc := "Müller.txt"
	nfd := "Mu\u0308ller.txt"
	if FoldKey(nfc) != FoldKey(nfd) {
		t.Fatal("NFC and NFD forms must have the same fold key")
	}
	if g := Collisions([]string{nfc, nfd}); len(g) != 1 {
		t.Fatalf("expected one collision group, got %v", g)
	}
}

func TestCollisionProblems_TrackedKeepsName(t *testing.T) {
	groups := [][]string{{"Angebot.docx", "angebot.docx"}}

	ps := CollisionProblems(groups, nil)
	want := []Problem{{Path: "angebot.docx", Code: CaseCollision, Detail: "Angebot.docx"}}
	if !reflect.DeepEqual(ps, want) {
		t.Fatalf("untracked: got %v", ps)
	}

	tracked := func(p string) bool { return p == "angebot.docx" }
	ps = CollisionProblems(groups, tracked)
	want = []Problem{{Path: "Angebot.docx", Code: CaseCollision, Detail: "angebot.docx"}}
	if !reflect.DeepEqual(ps, want) {
		t.Fatalf("tracked: got %v", ps)
	}
}
