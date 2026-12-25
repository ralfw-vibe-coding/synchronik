package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"synchronik/internal/config"
	"synchronik/internal/engine"
	"synchronik/internal/git"
	"synchronik/internal/state"
)

// cmdPending lists local changes that have not reached the server yet (step 8b).
func cmdPending(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk pending", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the lists as JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dirs, err := folders(profile, fs.Args())
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := engine.New(git.Git{}, version)
	type repoPending struct {
		Repo  string               `json:"repo"`
		Files []engine.PendingFile `json:"files"`
	}
	var all []repoPending
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		files, err := eng.Pending(ctx, abs)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
			code = 1
			continue
		}
		all = append(all, repoPending{Repo: abs, Files: files})
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(all); err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 1
		}
		return code
	}
	for _, r := range all {
		if len(r.Files) == 0 {
			fmt.Fprintf(stdout, "%s: nothing pending\n", r.Repo)
			continue
		}
		fmt.Fprintf(stdout, "%s: %d pending\n", r.Repo, len(r.Files))
		for _, f := range r.Files {
			line := fmt.Sprintf("  %-9s %s", f.State, f.Path)
			switch f.State {
			case engine.PendingWaiting:
				line += " (sent at " + f.ReadyAt.Local().Format("15:04:05") + ", or now with \"synk push\")"
			case engine.PendingReady:
				line += " (sent with the next pass)"
			case engine.PendingUnpushed:
				line += " (committed, not yet on the server)"
			case engine.PendingHeld:
				line += " (see \"synk deletions\")"
			case engine.PendingBlocked:
				line += ": " + f.Reason
			}
			fmt.Fprintln(stdout, line)
		}
	}
	return code
}

// cmdPush sends local changes right away, without waiting for the quiet time (step 8b).
// Without arguments it sends everything of all folders; otherwise each argument is a
// registered folder (everything in it) or a file or folder inside one.
func cmdPush(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	if err := checkGit(ctx); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	targets := map[string][]string{} // repo → paths; empty list = everything
	var order []string
	add := func(repo, rel string) {
		if _, ok := targets[repo]; !ok {
			order = append(order, repo)
			targets[repo] = []string{}
		}
		if rel != "" {
			targets[repo] = append(targets[repo], rel)
		}
	}
	if len(args) == 0 {
		dirs, err := folders(profile, nil)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 1
		}
		for _, d := range dirs {
			add(d, "")
		}
	} else {
		repos, err := registered(profile)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 1
		}
		for _, a := range args {
			repo, rel, ok := locate(repos, a)
			if !ok {
				fmt.Fprintf(stderr, "synk: %s is not inside a folder of profile %q\n", a, profile)
				return 1
			}
			add(repo, rel)
			if rel == "" {
				targets[repo] = []string{"."} // the whole folder, even if files were named too
			}
		}
	}
	eng := engine.New(git.Git{}, version)
	code := 0
	for _, repo := range order {
		paths := targets[repo]
		if len(paths) == 1 && paths[0] == "." {
			paths = nil
		}
		r := eng.Push(ctx, repo, paths)
		printResult(stdout, repo, r)
		if r.Status != state.Synced && r.Status != state.Pending {
			code = 1
		}
	}
	return code
}

// registered returns the folders of the profile.
func registered(profile string) ([]string, error) {
	profDir, err := profileDir(profile)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(profDir)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, r := range cfg.Repos {
		dirs = append(dirs, r.Path)
	}
	return dirs, nil
}

// locate finds the registered folder containing p and the path inside it ("" for the
// folder itself). The innermost folder wins.
func locate(repos []string, p string) (repo, rel string, ok bool) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", "", false
	}
	if real, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		abs = filepath.Join(real, filepath.Base(abs)) // the file itself may be gone (deletion)
	}
	for _, r := range repos {
		rr := r
		if real, err := filepath.EvalSymlinks(r); err == nil {
			rr = real
		}
		rp, err := filepath.Rel(rr, abs)
		if err != nil || rp == ".." || strings.HasPrefix(rp, ".."+string(os.PathSeparator)) {
			continue
		}
		if !ok || len(r) > len(repo) {
			repo, ok = r, true
			rel = filepath.ToSlash(rp)
			if rel == "." {
				rel = ""
			}
		}
	}
	return repo, rel, ok
}
