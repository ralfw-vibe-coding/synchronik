package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// The app speaks German or English. The choice is saved in gui.json next to synk's
// configuration; without a choice the language of the computer decides (German if it is
// set to German, otherwise English).

// Languages the app knows.
var languages = []string{"de", "en"}

// guiPrefs is gui.json: settings of the app itself (not of synk or a folder).
type guiPrefs struct {
	Language string `json:"language,omitempty"`
	Folder   string `json:"folder,omitempty"` // where new folders go
}

// prefsFile is gui.json in synk's profile directory
// (<$SYNK_HOME or user config dir/synchronik>/profiles/<profile>), so every profile, e.g.
// each test app, keeps its own choices.
func prefsFile() (string, error) {
	base := os.Getenv("SYNK_HOME")
	if base == "" {
		d, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(d, "synchronik")
	}
	profile := os.Getenv("SYNK_PROFILE")
	if profile == "" || strings.ContainsAny(profile, `/\`) || strings.HasPrefix(profile, ".") {
		profile = "default" // synk rejects such names anyway
	}
	return filepath.Join(base, "profiles", profile, "gui.json"), nil
}

func loadPrefs() guiPrefs {
	var p guiPrefs
	if f, err := prefsFile(); err == nil {
		if b, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(b, &p)
		}
	}
	return p
}

func savePrefs(p guiPrefs) error {
	f, err := prefsFile()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(p, "", "  ")
	tmp := f + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f)
}

// chooseLanguage is the effective language: the saved choice if valid, otherwise "de"
// for a German system language, otherwise "en".
func chooseLanguage(saved, system string) string {
	for _, l := range languages {
		if saved == l {
			return l
		}
	}
	if strings.HasPrefix(strings.ToLower(system), "de") {
		return "de"
	}
	return "en"
}

// systemLanguage returns the computer's preferred language as a tag like "de-DE" or "en".
func systemLanguage() string {
	switch runtime.GOOS {
	case "darwin":
		// The first entry of the preferred languages, e.g. ( "de-DE", "en-DE" ).
		if out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			if tag := firstQuoted(string(out)); tag != "" {
				return tag
			}
		}
		if out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output(); err == nil {
			return strings.TrimSpace(string(out))
		}
	case "windows":
		return windowsLanguage()
	}
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// firstQuoted returns the first entry of a plist array as printed by "defaults read".
func firstQuoted(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "("))
	first, _, _ := strings.Cut(s, ",")
	first = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(first), ")"))
	return strings.Trim(first, `"`)
}

// Language returns the app's language, "de" or "en".
func (s *Synk) Language() string {
	return chooseLanguage(loadPrefs().Language, systemLanguage())
}

// SetLanguage saves the app's language and tells all windows (they reload) and the menu.
func (s *Synk) SetLanguage(lang string) error {
	if chooseLanguage(lang, "") != lang {
		return fmt.Errorf("unknown language %q", lang)
	}
	p := loadPrefs()
	p.Language = lang
	if err := savePrefs(p); err != nil {
		return err
	}
	if s.onLanguage != nil {
		s.onLanguage(lang)
	}
	if s.app != nil {
		s.app.Event.Emit("language", lang)
	}
	return nil
}

// tr picks the text for the language (for the few texts the Go side shows itself).
func tr(lang, de, en string) string {
	if lang == "de" {
		return de
	}
	return en
}
