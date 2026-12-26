//go:build windows

package main

import "os/exec"

// stopGracefully ends the process. Windows has no Ctrl-C for background processes;
// a pass interrupted here is finished by the next one (A11).
func stopGracefully(cmd *exec.Cmd) { _ = cmd.Process.Kill() }
