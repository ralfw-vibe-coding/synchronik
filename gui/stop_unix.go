//go:build !windows

package main

import (
	"os/exec"
	"syscall"
	"time"
)

// stopGracefully sends an interrupt (like Ctrl-C) and waits a while for the pass to end.
func stopGracefully(cmd *exec.Cmd) {
	_ = cmd.Process.Signal(syscall.SIGINT)
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
	}
}
