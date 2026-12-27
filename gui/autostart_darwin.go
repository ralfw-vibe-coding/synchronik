package main

import (
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// launchAgent returns the plist path for this app (named after its bundle id, so the
// test apps "Synchronik Ralf" etc. each have their own) and the bundle.
func launchAgent() (plist, bundle string, err error) {
	bundle = appBundle()
	if bundle == "" {
		return "", "", errNoAutostart
	}
	out, err := exec.Command("/usr/bin/plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-", filepath.Join(bundle, "Contents", "Info.plist")).Output()
	id := strings.TrimSpace(string(out))
	if err != nil || id == "" {
		return "", "", fmt.Errorf("reading the bundle id: %v", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", id+".plist"), bundle, nil
}

func autostartEnabled() (bool, error) {
	plist, bundle, err := launchAgent()
	if err != nil {
		return false, err
	}
	b, err := os.ReadFile(plist)
	if err != nil {
		return false, nil
	}
	// Only if it still points to this app (it may have been moved).
	return strings.Contains(string(b), html.EscapeString(bundle)), nil
}

func setAutostart(on bool) error {
	plist, bundle, err := launchAgent()
	if err != nil {
		return err
	}
	if !on {
		if err := os.Remove(plist); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	content := launchAgentPlist(strings.TrimSuffix(filepath.Base(plist), ".plist"), bundle)
	if err := os.MkdirAll(filepath.Dir(plist), 0o755); err != nil {
		return err
	}
	return os.WriteFile(plist, []byte(content), 0o644)
}

// launchAgentPlist starts the bundle at login. "open" starts it through LaunchServices like
// a double click, so its LSEnvironment applies; launchd only starts it, no keep-alive.
func launchAgentPlist(label, bundle string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + html.EscapeString(label) + `</string>
	<key>ProgramArguments</key>
	<array>
		<string>/usr/bin/open</string>
		<string>-a</string>
		<string>` + html.EscapeString(bundle) + `</string>
		<string>--args</string>
		<string>` + autostartArg + `</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`
}
