//go:build !windows

package fsx

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const lsofTimeout = 5 * time.Second

// BeingWritten reports whether another program is writing the file right now and
// keeps others from reading it. Unix systems do not lock files, so this is never true.
func BeingWritten(path string) bool { return false }

// OpenFiles reports which of the given files are held open, and by which processes
// (command names), using lsof. An error means the check could not be done (no lsof,
// timeout); the result is then incomplete and only the lock file check applies.
func OpenFiles(ctx context.Context, paths []string) (map[string][]string, error) {
	open := map[string][]string{}
	if len(paths) == 0 {
		return open, nil
	}
	bin, err := exec.LookPath("lsof")
	if err != nil {
		return open, fmt.Errorf("lsof not found")
	}
	// lsof reports resolved paths (e.g. /private/var on macOS).
	byReal := map[string]string{}
	args := []string{"-w", "+c", "0", "-F", "cn", "--"} // full command names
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
	out, err := exec.CommandContext(ctx, bin, args...).Output()
	if ctx.Err() != nil {
		return open, fmt.Errorf("lsof did not answer within %s", lsofTimeout)
	}
	var ee *exec.ExitError
	if err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 1) { // exit 1: none open
		return open, fmt.Errorf("lsof failed: %v", err)
	}
	// Records: "p<pid>", "c<command>", then "f<fd>" and "n<name>" per open file.
	command := ""
	for _, line := range strings.Split(string(out), "\n") {
		if c, ok := strings.CutPrefix(line, "c"); ok {
			command = c
		} else if name, ok := strings.CutPrefix(line, "n"); ok {
			if p, ok := byReal[name]; ok {
				open[p] = append(open[p], command)
			}
		}
	}
	return open, nil
}
