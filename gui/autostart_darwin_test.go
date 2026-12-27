package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLaunchAgentPlistIsValid(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x.plist")
	content := launchAgentPlist("org.synchronik.app.test.ralf", "/Users/x/Synchronik & Co/Synchronik Ralf.app")
	if err := os.WriteFile(f, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/usr/bin/plutil", "-lint", f).CombinedOutput(); err != nil {
		t.Fatalf("plutil: %v %s", err, out)
	}
	out, err := exec.Command("/usr/bin/plutil", "-extract", "ProgramArguments.2", "raw", "-o", "-", f).Output()
	if err != nil || strings.TrimSpace(string(out)) != "/Users/x/Synchronik & Co/Synchronik Ralf.app" {
		t.Errorf("bundle path %q, %v", out, err)
	}
}
