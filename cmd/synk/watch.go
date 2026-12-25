package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"synchronik/internal/engine"
	"synchronik/internal/git"
	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// maxSleep bounds how long watch sleeps, so folders added, removed or resumed in the
// meantime are noticed without a restart.
const maxSleep = 15 * time.Second

// cmdWatch runs sync passes until interrupted (architecture 2, L3): per folder every
// synk.interval (default 1 minute), earlier when local changes leave their quiet time.
// It prints a line whenever the result of a folder changes.
func cmdWatch(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	if _, err := folders(profile, args); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	if err := checkGit(ctx); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	profDir, err := profileDir(profile)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	lock, err := state.Acquire(filepath.Join(profDir, "watch"))
	if errors.Is(err, state.ErrLocked) {
		fmt.Fprintf(stderr, "synk: watch is already running for profile %q\n", profile)
		return 1
	}
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	defer lock.Release()

	// Stop on Ctrl-C or SIGTERM, but let a running pass finish (N4).
	stop, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	passCtx := context.WithoutCancel(ctx)

	eng := engine.New(git.Git{}, version)
	next := map[string]time.Time{}
	last := map[string]state.Result{}
	fmt.Fprintf(stdout, "%s watching profile %q (Ctrl-C to stop)\n", time.Now().Format("15:04:05"), profile)
	for {
		dirs, err := folders(profile, args) // reread: folders may have been added or removed
		if err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
		}
		wake := time.Now().Add(maxSleep)
		for _, d := range dirs {
			if stop.Err() != nil {
				break
			}
			abs, err := filepath.Abs(d)
			if err != nil {
				abs = d
			}
			if t, ok := next[abs]; ok && time.Now().Before(t) {
				if t.Before(wake) {
					wake = t
				}
				continue
			}
			r := eng.Sync(passCtx, abs)
			if prev, ok := last[abs]; !ok || !state.Same(prev, r) {
				fmt.Fprint(stdout, time.Now().Format("15:04:05")+" ")
				printResult(stdout, abs, r)
			}
			last[abs] = r
			n := plan.NextPass(r.Status, engine.ReadyAt(r), time.Now(), eng.Interval(passCtx, abs))
			next[abs] = n
			if n.Before(wake) {
				wake = n
			}
		}
		select {
		case <-stop.Done():
			fmt.Fprintf(stdout, "%s stopped\n", time.Now().Format("15:04:05"))
			return 0
		case <-time.After(time.Until(wake)):
		}
	}
}
