package main

import "testing"

func TestChooseLanguage(t *testing.T) {
	for _, c := range []struct{ saved, system, want string }{
		{"", "de-DE", "de"},
		{"", "de", "de"},
		{"", "en-DE", "en"},
		{"", "fr-FR", "en"},
		{"", "", "en"},
		{"en", "de-DE", "en"},
		{"de", "en-US", "de"},
		{"xx", "de-AT", "de"},
	} {
		if got := chooseLanguage(c.saved, c.system); got != c.want {
			t.Errorf("chooseLanguage(%q, %q) = %q, want %q", c.saved, c.system, got, c.want)
		}
	}
}

func TestFirstQuoted(t *testing.T) {
	for in, want := range map[string]string{
		"(\n    \"de-DE\",\n    \"en-DE\"\n)\n": "de-DE",
		"(\n    en\n)\n":                        "en",
		"(\n    \"zh-Hans-DE\"\n)":              "zh-Hans-DE",
	} {
		if got := firstQuoted(in); got != want {
			t.Errorf("firstQuoted(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLanguageIsSavedPerHome(t *testing.T) {
	t.Setenv("SYNK_HOME", t.TempDir())
	s := &Synk{}
	if err := s.SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	if got := s.Language(); got != "en" {
		t.Errorf("Language() = %q after SetLanguage(en)", got)
	}
	if err := s.SetLanguage("de"); err != nil || s.Language() != "de" {
		t.Errorf("Language() = %q, err %v", s.Language(), err)
	}
	if err := s.SetLanguage("fr"); err == nil {
		t.Error("unknown language accepted")
	}
}
