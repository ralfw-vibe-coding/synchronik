//go:build !windows

package fsx

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const lsofTimeout = 5 * time.Second

// BeingWritten reports whether another program is writing the file right now and
// keeps others from reading it. Unix systems do not lock files, so this is never true.
func BeingWritten(path string) bool { return false }

// OpenFiles reports which of the given files are held open by some process, using lsof.
// Without lsof nothing is detected (the lock file check still applies).
func OpenFiles(ctx context.Context, paths []string) (map[string]bool, error) {
	open := map[string]bool{}
	if len(paths) == 0 {
		return open, nil
	}
	bin, err := exec.LookPath("lsof")
	if err != nil {
		return open, nil
	}
	// lsof reports resolved paths (e.g. /private/var on macOS).
	byReal := map[string]string{}
	args := []string{"-w", "-F", "n", "--"}
	for _, p := range paths {
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			continue
		}
		byReal[real] = p
		args = append(args, real)
	}
	if len(byReal) == 0 {
		return open, nil
	}
	// lsof can block on unreachable network volumes; never let it stall a sync pass.
	ctx, cancel := context.WithTimeout(ctx, lsofTimeout)
	defer cancel()
	out, _ := exec.CommandContext(ctx, bin, args...).Output() // exit 1: none open
	for _, line := range strings.Split(string(out), "\n") {
		if name, ok := strings.CutPrefix(line, "n"); ok {
			if p, ok := byReal[name]; ok {
				open[p] = true
			}
		}
	}
	return open, nil
}
