package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"synchronik/internal/testenv"
)

// The rules are checked against real git, so pattern syntax mistakes are caught.

func TestExcludeBlock_WithRealGit(t *testing.T) {
	env := testenv.New(t)
	a := env.Clone("anna")
	if err := os.WriteFile(filepath.Join(a.Dir, ".git", "info", "exclude"), []byte(ExcludeBlock()), 0o644); err != nil {
		t.Fatal(err)
	}

	ignored := []string{
		".DS_Store", "Projekte/.DS_Store", "._Angebot.docx", "Thumbs.db", "Projekte/desktop.ini",
		"~$gebot.docx", "Projekte/~$Kalkulation.xlsx", "~WRL0001.tmp", ".~lock.Angebot.odt#",
		"export.tmp", ".Spotlight-V100/store.db",
	}
	kept := []string{
		"Angebot.docx", "Projekte/Kalkulation.xlsx", "notizen.md", "Tmp/a.txt", "temp.txt", "$Kosten.xlsx",
	}
	for _, p := range append(append([]string{}, ignored...), kept...) {
		a.Write(p, "x")
	}
	for _, p := range ignored {
		if !isIgnored(a, p) {
			t.Errorf("%s should be ignored", p)
		}
	}
	for _, p := range kept {
		if isIgnored(a, p) {
			t.Errorf("%s should not be ignored", p)
		}
	}
}

func isIgnored(c *testenv.Clone, p string) bool {
	_, err := c.TryGit("check-ignore", "-q", "--no-index", p)
	return err == nil
}

func TestAttributesBlock_WithRealGit(t *testing.T) {
	env := testenv.New(t)
	a := env.Clone("anna")
	a.Write(".gitattributes", AttributesBlock())

	lfs := []string{"Angebot.docx", "Kalkulation.XLSX", "Foto.JPG", "plan.pdf", "Makefile", "brief.rtf", "mail.eml", "Ordner/x.unknownext"}
	text := []string{".gitattributes", ".gitignore", "notizen.md", "LISTE.CSV", "Ordner/daten.Json", "skript.ps1", "grafik.svg"}

	for _, p := range lfs {
		if got := attr(a, "filter", p); got != "lfs" {
			t.Errorf("%s: filter=%q, want lfs", p, got)
		}
	}
	for _, p := range text {
		if got := attr(a, "filter", p); got != "unspecified" {
			t.Errorf("%s: filter=%q, want unspecified", p, got)
		}
		if got := attr(a, "text", p); got != "unset" {
			t.Errorf("%s: text=%q, want unset (no EOL conversion)", p, got)
		}
	}
}

func attr(c *testenv.Clone, name, p string) string {
	out := strings.TrimSpace(c.Git("check-attr", name, "--", p))
	return out[strings.LastIndex(out, ": ")+2:]
}
