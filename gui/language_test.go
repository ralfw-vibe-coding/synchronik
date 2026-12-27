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

func TestPrefsArePerProfile(t *testing.T) {
	t.Setenv("SYNK_HOME", t.TempDir())
	t.Setenv("SYNK_PROFILE", "anna")
	s := &Synk{}
	if err := s.SetLanguage("en"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SYNK_PROFILE", "bernd")
	if p := loadPrefs(); p.Language != "" {
		t.Errorf("bernd sees anna's choice %q", p.Language)
	}
}

func TestFolderChoiceBeatsEnvironment(t *testing.T) {
	t.Setenv("SYNK_HOME", t.TempDir())
	t.Setenv("SYNCHRONIK_FOLDER", "/tmp/from-env")
	s := &Synk{}
	if got := s.Defaults().Folder; got != "/tmp/from-env" {
		t.Errorf("default folder %q", got)
	}
	if err := s.SetFolder("/tmp/chosen"); err != nil {
		t.Fatal(err)
	}
	if got := s.Defaults().Folder; got != "/tmp/chosen" {
		t.Errorf("chosen folder ignored: %q", got)
	}
	if err := s.SetFolder("relative"); err == nil {
		t.Error("relative location accepted")
	}
}

func TestGermanMenuLabels(t *testing.T) {
	for en, de := range map[string]string{
		"About Synchronik": "Über Synchronik",
		"Hide Synchronik":  "Synchronik ausblenden",
		"Hide Others":      "Andere ausblenden",
		"Quit Synchronik":  "Synchronik beenden",
		"Paste":            "Einsetzen",
		"Settings…":        "Einstellungen …",
		"Something new":    "Something new",
	} {
		if got := germanMenuLabel(en); got != de {
			t.Errorf("germanMenuLabel(%q) = %q, want %q", en, got, de)
		}
	}
}

func TestTestAppsNeverStartAtLogin(t *testing.T) {
	t.Setenv("SYNK_HOME", t.TempDir())
	t.Setenv("SYNK_NO_AUTOSTART", "1")
	s := &Synk{}
	if err := s.SetAutostart(true); err == nil {
		t.Fatal("test app could switch on autostart")
	}
	if s.AppSettings().AutostartAvailable {
		t.Error("switch offered for a test app")
	}
}
