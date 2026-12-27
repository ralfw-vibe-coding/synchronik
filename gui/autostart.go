package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// Starting with the computer (MVP 8): the app registers itself with the system; synk has
// no autostart of its own. macOS: a LaunchAgent in ~/Library/LaunchAgents that opens the
// app bundle at login. Windows: a value under HKCU\...\CurrentVersion\Run. Both need no
// admin rights and no signed app. Started that way, the app gets autostartArg and keeps
// its main window hidden.

const autostartArg = "--autostart"

// errNoAutostart: not an installed app (e.g. "go run" during development) or a test app.
var errNoAutostart = errors.New("starting with the computer is not possible for this app")

func startedAtLogin() bool { return slices.Contains(os.Args[1:], autostartArg) }

// appBundle returns the .app folder the program runs from (macOS), or "".
func appBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	b := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // X.app/Contents/MacOS/prog
	if filepath.Ext(b) != ".app" || filepath.Base(filepath.Dir(exe)) != "MacOS" {
		return ""
	}
	return b
}

// AppSettings are the settings of the app itself, for the settings page.
type AppSettings struct {
	Language           string `json:"language"`
	Folder             string `json:"folder"`
	Autostart          bool   `json:"autostart"`
	AutostartAvailable bool   `json:"autostart_available"`
	Version            string `json:"version"`         // commit the app was built from (git describe)
	Built              string `json:"built,omitempty"` // when it was built (RFC 3339)
}

// AppSettings returns language, location for new folders and autostart.
func (s *Synk) AppSettings() AppSettings {
	on, err := autostartEnabled()
	return AppSettings{Language: s.Language(), Folder: s.Defaults().Folder, Autostart: on, AutostartAvailable: err == nil && autostartAllowed(),
		Version: version, Built: built}
}

// SetAutostart switches starting with the computer on or off. It is off until the user
// switches it on; the app never switches it on by itself.
func (s *Synk) SetAutostart(on bool) error {
	if !autostartAllowed() {
		return errNoAutostart
	}
	return setAutostart(on)
}

// autostartAllowed is false for apps that must never start at login: the test apps
// (SYNK_NO_AUTOSTART in their Info.plist) and development builds.
func autostartAllowed() bool { return os.Getenv("SYNK_NO_AUTOSTART") == "" }

// SetFolder sets where new folders go ("" = the default).
func (s *Synk) SetFolder(dir string) error {
	if dir != "" && !filepath.IsAbs(dir) {
		return errors.New("the location must be an absolute path")
	}
	p := loadPrefs()
	p.Folder = dir
	return savePrefs(p)
}
