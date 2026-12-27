// Package git is the only place where synk talks to Git (architecture guideline L2).
// It runs the real git binary as a child process. It makes no decisions of its own (L8).
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Git runs git commands.
type Git struct {
	// Bin is the git executable. Empty means "git" from PATH.
	Bin string
	// Env is appended to the environment of every git process (e.g. GIT_CONFIG_GLOBAL in tests).
	Env []string
}

// Error is returned when git exits with a non-zero status.
type Error struct {
	Args     []string
	ExitCode int
	Stderr   string
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = "no error output"
	}
	return fmt.Sprintf("git %s: exit %d: %s", strings.Join(e.Args, " "), e.ExitCode, msg)
}

// ExitCode returns the exit code of a failed git command, or -1 if err is not a git error.
func ExitCode(err error) int {
	var ge *Error
	if errors.As(err, &ge) {
		return ge.ExitCode
	}
	return -1
}

// IsIndexLocked reports whether git failed because another process holds .git/index.lock.
func IsIndexLocked(err error) bool {
	var ge *Error
	return errors.As(err, &ge) && strings.Contains(ge.Stderr, "index.lock': File exists")
}

func (g Git) bin() string {
	if g.Bin == "" {
		return "git"
	}
	return g.Bin
}

// Run executes git with args in dir and returns stdout.
func (g Git) Run(ctx context.Context, dir string, args ...string) (string, error) {
	return g.RunInput(ctx, dir, nil, args...)
}

// RunInput executes git with args in dir, feeding stdin, and returns stdout.
func (g Git) RunInput(ctx context.Context, dir string, stdin []byte, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, g.bin(), args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), g.Env...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return stdout.String(), &Error{Args: args, ExitCode: ee.ExitCode(), Stderr: stderr.String()}
		}
		return stdout.String(), fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return stdout.String(), nil
}

// RunTo executes git with args in dir and streams stdout to w (for file contents, which
// can be large).
func (g Git) RunTo(ctx context.Context, dir string, w io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, g.bin(), args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), g.Env...)
	var stderr bytes.Buffer
	cmd.Stdout = w
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return &Error{Args: args, ExitCode: ee.ExitCode(), Stderr: stderr.String()}
		}
		return fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// Version returns the version of the git binary.
func (g Git) Version(ctx context.Context) (Version, error) {
	out, err := g.Run(ctx, "", "version")
	if err != nil {
		return Version{}, err
	}
	return ParseVersion(out)
}
