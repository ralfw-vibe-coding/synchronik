package main

import (
	"os"
	"os/exec"
	"strings"
)

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

// runValue names the entry after the profile, so several profiles can start.
func runValue() string {
	if p := os.Getenv("SYNK_PROFILE"); p != "" && p != "default" {
		return "Synchronik (" + p + ")"
	}
	return "Synchronik"
}

func autostartEnabled() (bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, errNoAutostart
	}
	out, err := exec.Command("reg", "query", runKey, "/v", runValue()).Output()
	if err != nil {
		return false, nil
	}
	return strings.Contains(strings.ToLower(string(out)), strings.ToLower(exe)), nil
}

func setAutostart(on bool) error {
	if !on {
		if ok, _ := autostartEnabled(); !ok {
			return nil
		}
		return exec.Command("reg", "delete", runKey, "/v", runValue(), "/f").Run()
	}
	exe, err := os.Executable()
	if err != nil {
		return errNoAutostart
	}
	return exec.Command("reg", "add", runKey, "/v", runValue(), "/t", "REG_SZ", "/d", `"`+exe+`" `+autostartArg, "/f").Run()
}
