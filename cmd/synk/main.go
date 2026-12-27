// Command synk is the sync engine of Synchronik.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"synchronik/internal/config"
	"synchronik/internal/engine"
	"synchronik/internal/git"
	"synchronik/internal/gitlab"
	"synchronik/internal/plan"
	"synchronik/internal/state"
)

// version is set at build time via -ldflags "-X main.version=…".
var version = "dev"

const usage = `synk – Synchronik sync engine

Usage:
  synk [--profile <name>] <command> [arguments]

Commands:
  login --client-id <id> [--no-browser] [--json] [<gitlab address>]
              Log in to GitLab (default https://gitlab.com): confirm in the
              browser that Synchronik may access your repositories. <id> is the
              Application ID of your organization's OAuth application
              "Synchronik" (from your administrator; remembered for later
              logins). The login goes into the system keychain, per profile,
              and renews itself.
  login --token | --token-stdin [<gitlab address>]
              Log in with a personal access token instead (scopes read_api,
              read_repository, write_repository).
  logout [<gitlab address>]
              Remove the login from the profile.
  repos [--json] [<gitlab address>]
              List the repositories you are a member of, with your role.
  add [--full-history] [--user-name <name>] [--user-email <email>] <repository> <folder>
              Clone a repository into a new, empty folder and register it.
              <repository> is "group/project" (from "synk repos"), a GitLab
              address, or a local path. Author and access rights (read-only or
              read-write) come from the GitLab account.
  sync [<folder>...]
              Run one sync pass for the given folders, or for all registered
              folders of the profile. Exit code 0 only if all are synced.
  watch [<folder>...]
              Keep synchronizing until stopped (Ctrl-C): a pass per folder every
              synk.interval (default 1m), and as soon as changes have settled.
  pending [--json] [<folder>...]
              List local changes that have not reached the server yet: waiting
              for the quiet time, ready, committed but not pushed, held back
              deletions, or blocked (invalid name, too large).
  push [<folder or file>...]
              Send local changes now, without waiting for the quiet time. Without
              arguments: everything in all folders. Files still being written and
              held-back deletions stay protected.
  log [--json] [--limit <n>] [--since <date>] [<folder>...]
              Show the activity: who changed which files when, newest first
              (default: the last 200 entries of all folders).
  status [--json] [<folder>...]
              Show the result of the last pass, without running one.
  pause [<folder>...]
              Stop synchronizing until "synk resume".
  resume [<folder>...]
              Continue synchronizing.
  remove <folder>
              Stop synchronizing a folder and unregister it from the profile.
              The folder and its files stay as they are.
  conflicts [--json] [<folder>...]
              List open conflicted copies, grouped by original file, and files
              that were changed but deleted elsewhere. A conflict is resolved
              when its copy is deleted or renamed, or with "synk resolve".
  resolve <folder> <file> --keep accepted|other|both
              Decide the next conflict of a file: keep the version with the
              name (the oldest other version goes), the other version (it takes
              the name), or both (the copy gets a normal name). For a file that
              was deleted elsewhere, "other" deletes it after all. The version
              that goes stays in the history.
  versions <folder> [<file>] [--json]
              Without a file: the files of the folder and the deleted files.
              With a file: its earlier versions, newest first (renames are
              followed); "*" marks the current one.
  restore <folder> <file> --version <commit> [--to <path>]
              Bring back an earlier version (also of a deleted file) as a new
              change; the next sync sends it. Unsent local changes are never
              overwritten. With --to, only write that version to <path> (to look
              at it); the folder stays as it is.
  settings [--json] [--set <name>=<value>]... [<folder>...]
              Show or change folder settings: quiet_time (wait after the last
              change, e.g. 2m or 120), interval (how often to check the server),
              delete_threshold (hold back deletions from this many files, 0:
              never), notify (changes of others: none, all, or added,modified,
              deleted).
  notifications [--json] [--ignore <id>]... [--ignore-all] [<folder>...]
              List notifications, newest first: problems that appeared (e.g. a
              new conflict, held-back deletions) and, if wanted ("synk settings
              --set notify=…"), changes of others. A problem that is resolved
              (also on another computer) is no longer listed. --ignore sets one
              aside (it stays listed and can still be resolved), --ignore-all
              all of them.
  deletions [--confirm | --revert] [<folder>...]
              List deletions held back because too many files were deleted at
              once. --confirm commits them (the next sync sends them to the
              server), --revert restores the files.
  credential get|store|erase
              Git credential helper (used by git, not by people)
  version     Show synk and git versions and check requirements
  help        Show this help

Environment:
  SYNK_PROFILE   Profile to use (default "default")
  SYNK_HOME      Configuration directory (default: OS user config dir/synchronik)
`

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// stdin is read by "login" and "credential"; tests replace it.
var stdin io.Reader = os.Stdin

// newGit returns the git runner. Git must never ask on the terminal or in a dialog: synk
// runs unattended, and credentials come only from "synk credential" (architecture 7).
func newGit() git.Git {
	return git.Git{Env: []string{"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=", "GCM_INTERACTIVE=never"}}
}

func newEngine() engine.Engine {
	e := engine.New(newGit(), version)
	if exe, err := os.Executable(); err == nil {
		if abs, err := filepath.EvalSymlinks(exe); err == nil {
			exe = abs
		}
		e.Exe = exe
	}
	return e
}

// run is main without process globals, so it can be tested.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	profile := fs.String("profile", envOr("SYNK_PROFILE", "default"), "profile name")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if fs.NArg() == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch cmd := fs.Arg(0); cmd {
	case "add":
		return cmdAdd(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "sync":
		return cmdSync(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "watch":
		return cmdWatch(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "pending":
		return cmdPending(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "push":
		return cmdPush(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "log":
		return cmdLog(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "status":
		return cmdStatus(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "pause", "resume":
		return cmdPause(ctx, *profile, cmd == "pause", fs.Args()[1:], stdout, stderr)
	case "remove":
		return cmdRemove(*profile, fs.Args()[1:], stdout, stderr)
	case "conflicts":
		return cmdConflicts(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "settings":
		return cmdSettings(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "notifications":
		return cmdNotifications(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "resolve":
		return cmdResolve(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "versions":
		return cmdVersions(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "restore":
		return cmdRestore(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "deletions":
		return cmdDeletions(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "login":
		return cmdLogin(ctx, *profile, fs.Args()[1:], stdin, stdout, stderr)
	case "logout":
		return cmdLogout(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "repos":
		return cmdRepos(ctx, *profile, fs.Args()[1:], stdout, stderr)
	case "credential":
		return cmdCredential(ctx, *profile, fs.Args()[1:], stdin, stdout, stderr)
	case "version":
		return cmdVersion(ctx, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "synk: unknown command %q\n\n%s", cmd, usage)
		return 2
	}
}

func cmdVersion(ctx context.Context, stdout, stderr io.Writer) int {
	fmt.Fprintf(stdout, "synk %s\n", version)
	v, err := newGit().Version(ctx)
	if err != nil {
		fmt.Fprintf(stderr, "git: not found or not working: %v\n", err)
		return 1
	}
	if !v.AtLeast(git.MinVersion) {
		fmt.Fprintf(stdout, "git %s (too old, %s or newer required)\n", v, git.MinVersion)
		return 1
	}
	fmt.Fprintf(stdout, "git %s (ok)\n", v)
	return 0
}

func cmdAdd(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	userName := fs.String("user-name", "", "author name for commits in this folder")
	userEmail := fs.String("user-email", "", "author email for commits in this folder")
	fullHistory := fs.Bool("full-history", false, "keep all versions of text files locally (default: only what is needed)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 2 {
		fmt.Fprintln(stderr, "usage: synk add [--full-history] [--user-name <name>] [--user-email <email>] <url> <folder>")
		return 2
	}
	profDir, err := profileDir(profile)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	if err := checkGit(ctx); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	remote := fs.Arg(0)
	if _, err := os.Stat(remote); err == nil { // a local path, not a URL
		if abs, err := filepath.Abs(remote); err == nil {
			remote = abs
		}
	}
	opts := engine.AddOptions{
		Remote: remote, Dir: fs.Arg(1), Profile: profile,
		UserName: *userName, UserEmail: *userEmail, FullHistory: *fullHistory,
	}
	if !strings.Contains(remote, "://") && !filepath.IsAbs(remote) {
		if opts.Remote, err = projectURL(profDir, remote); err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 1
		}
	}
	if repo, ok := gitlab.ParseRepoURL(opts.Remote); ok {
		if err := prepareGitLabAdd(ctx, profDir, profile, repo, &opts); err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 1
		}
	}
	remote = opts.Remote
	dir, err := newEngine().Add(ctx, opts)
	if err != nil {
		fmt.Fprintf(stderr, "synk: add failed: %v\n", err)
		return 1
	}
	cfg, err := config.Load(profDir)
	if err == nil {
		cfg.AddRepo(config.Repo{Path: dir, Remote: remote})
		err = config.Save(profDir, cfg)
	}
	if err != nil {
		fmt.Fprintf(stderr, "synk: cloned to %s, but could not register it in profile %q: %v\n", dir, profile, err)
		return 1
	}
	access := ""
	if opts.ReadOnly {
		access = ", read-only"
	}
	fmt.Fprintf(stdout, "added %s (profile %q%s)\n", dir, profile, access)
	return 0
}

// projectURL turns "group/project" into the address of the repository at the profile's
// GitLab instance.
func projectURL(profDir, project string) (string, error) {
	cfg, err := config.Load(profDir)
	if err != nil {
		return "", err
	}
	switch len(cfg.Accounts) {
	case 0:
		return "", fmt.Errorf("%q is no folder, and the profile is not logged in to GitLab; run \"synk login\" first", project)
	case 1:
		return cfg.Accounts[0].URL + "/" + strings.Trim(strings.TrimSuffix(project, ".git"), "/") + ".git", nil
	}
	return "", fmt.Errorf("the profile is logged in to several GitLab instances; give the full address of %q", project)
}

// prepareGitLabAdd checks login and access rights for a GitLab repository and completes
// the options: user name in the URL, author from the account, read-only for roles that
// may not push (F14).
func prepareGitLabAdd(ctx context.Context, profDir, profile string, repo gitlab.Repo, o *engine.AddOptions) error {
	cfg, err := config.Load(profDir)
	if err != nil {
		return err
	}
	a, ok := cfg.Account(repo.Base)
	if !ok {
		return fmt.Errorf("not logged in to %s in profile %q; run \"synk --profile %s login %s\" first", repo.Base, profile, profile, repo.Base)
	}
	if repo.Username != "" && repo.Username != a.Username {
		return fmt.Errorf("the address names user %s, but profile %q is logged in as %s", repo.Username, profile, a.Username)
	}
	secret, err := accountSecret(ctx, profile, profDir, a)
	if err != nil {
		return err
	}
	level, err := secret.Client(repo.Base).ProjectAccess(ctx, repo.Project)
	var ae *gitlab.Error
	switch {
	case errors.As(err, &ae) && ae.Status == 404:
		return fmt.Errorf("%s does not exist, or %s has no access to it", repo.Project, a.Username)
	case errors.As(err, &ae) && ae.Status == 401:
		return fmt.Errorf("%s does not accept the token of %s any more; run \"synk --profile %s login %s\"", repo.Base, a.Username, profile, repo.Base)
	case err != nil:
		return fmt.Errorf("could not check access rights: %v", err)
	case level < gitlab.Reporter:
		return fmt.Errorf("%s may not read the files of %s (ask for the role Reporter or higher)", a.Username, repo.Project)
	}
	o.ReadOnly = level < gitlab.Developer
	o.Remote = gitlab.WithUsername(o.Remote, a.Username)
	if o.UserName == "" {
		o.UserName = a.Name
	}
	if o.UserEmail == "" {
		o.UserEmail = a.Email
	}
	return nil
}

// folders returns the folders given on the command line, or all folders of the profile.
func folders(profile string, args []string) ([]string, error) {
	if len(args) > 0 {
		return args, nil
	}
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
	if len(dirs) == 0 {
		return nil, fmt.Errorf("no folders registered in profile %q (looked in %s); use \"synk add\", or set SYNK_HOME if the profile lives elsewhere", profile, filepath.Join(profDir, "config.json"))
	}
	return dirs, nil
}

func cmdSync(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	dirs, err := folders(profile, args)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	if err := checkGit(ctx); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		r := eng.Sync(ctx, abs)
		printResult(stdout, abs, r)
		if r.Status != state.Synced {
			code = 1
		}
	}
	return code
}

func cmdConflicts(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk conflicts", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the next decision per file as JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dirs, err := folders(profile, fs.Args())
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	if *asJSON {
		return conflictsJSON(ctx, eng, dirs, stdout, stderr)
	}
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		open, err := eng.Conflicts(ctx, abs)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
			code = 1
			continue
		}
		n := 0
		for _, c := range open {
			n += len(c)
		}
		list, err := eng.ConflictList(ctx, abs)
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
			code = 1
			continue
		}
		for _, c := range list {
			if c.Kind == engine.ConflictDeleted {
				by := ""
				if c.Other.Author != "" {
					by = " by " + c.Other.Author
				}
				fmt.Fprintf(stdout, "%s: %s was changed, but deleted%s; it was kept. Decide with \"synk resolve\".\n", abs, c.Path, by)
			}
		}
		if n == 0 {
			if len(list) == 0 {
				fmt.Fprintf(stdout, "%s: no open conflicts\n", abs)
			}
			continue
		}
		fmt.Fprintf(stdout, "%s: %d open conflicted %s\n", abs, n, plural(n, "copy", "copies"))
		origs := make([]string, 0, len(open))
		for o := range open {
			origs = append(origs, o)
		}
		sort.Strings(origs)
		for _, o := range origs {
			fmt.Fprintf(stdout, "  %s\n", o)
			for _, c := range open[o] {
				fmt.Fprintf(stdout, "    %s\n", c.Copy)
				if why := explainConflict(c); why != "" {
					fmt.Fprintf(stdout, "      %s\n", why)
				}
			}
		}
	}
	return code
}

func cmdDeletions(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk deletions", flag.ContinueOnError)
	fs.SetOutput(stderr)
	confirm := fs.Bool("confirm", false, "commit the held-back deletions")
	revert := fs.Bool("revert", false, "restore the deleted files")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *confirm && *revert {
		fmt.Fprintln(stderr, "synk: use either --confirm or --revert")
		return 2
	}
	dirs, err := folders(profile, fs.Args())
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		switch {
		case *confirm:
			n, err := eng.ConfirmDeletions(ctx, abs)
			if err != nil {
				fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
				code = 1
				continue
			}
			fmt.Fprintf(stdout, "%s: %d %s confirmed; the next sync sends %s to the server\n", abs, n, plural(n, "deletion", "deletions"), plural(n, "it", "them"))
		case *revert:
			n, err := eng.RevertDeletions(ctx, abs)
			if err != nil {
				fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
				code = 1
				continue
			}
			fmt.Fprintf(stdout, "%s: %d %s restored\n", abs, n, plural(n, "file", "files"))
		default:
			paths, err := eng.PendingDeletions(ctx, abs)
			if err != nil {
				fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
				code = 1
				continue
			}
			if len(paths) == 0 {
				fmt.Fprintf(stdout, "%s: no pending deletions\n", abs)
				continue
			}
			fmt.Fprintf(stdout, "%s: %d pending %s\n", abs, len(paths), plural(len(paths), "deletion", "deletions"))
			for _, p := range paths {
				fmt.Fprintf(stdout, "  %s\n", p)
			}
		}
	}
	return code
}

// explainConflict says in plain English why a conflicted copy exists and how to avoid it (F34).
func explainConflict(c plan.ConflictInfo) string {
	kept := "The version that kept the name"
	if c.By != "" {
		kept += " is by " + c.By
		if !c.At.IsZero() {
			kept += " (" + c.At.Local().Format("2006-01-02 15:04") + ")"
		}
	}
	kept += "."
	switch c.Cause {
	case plan.CauseConcurrentEdit:
		return "Changed at the same time on two computers. " + kept +
			" Tip: agree who edits which file, and keep synk running so changes travel quickly."
	case plan.CauseStaleSave:
		return "Saved in a program that still showed an older version, after a newer one had arrived. " + kept +
			" Tip: when a newer version arrives, close the file and open it again before editing."
	case plan.CauseEditedWhileDeferred:
		return "Changed while a newer version waited for the file to be closed. " + kept +
			" Tip: close a file when you are done, so newer versions can arrive."
	case plan.CauseCaseCollision:
		return "Two names that differ only in upper/lower case; macOS and Windows can only keep one. " + kept +
			" Tip: use clearly different names."
	case plan.CauseFileVsFolder:
		return "A file and a folder with the same name. " + kept + " Tip: use different names."
	}
	return ""
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func printResult(w io.Writer, dir string, r state.Result) {
	line := dir + ": " + r.Status
	if r.Head != "" && len(r.Head) >= 7 {
		line += " (" + r.Head[:7] + ")"
	}
	fmt.Fprintln(w, line)
	for _, m := range r.Messages {
		fmt.Fprintln(w, "  "+m.String())
	}
}

func cmdStatus(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the results as JSON (codes and parameters, N6)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	out := statusOutput{Profile: profile, Watching: watching(profile), Accounts: []accountInfo{}, Repos: []state.Result{}}
	if profDir, err := profileDir(profile); err == nil {
		if cfg, err := config.Load(profDir); err == nil {
			for _, a := range cfg.Accounts {
				out.Accounts = append(out.Accounts, accountInfo{URL: a.URL, Username: a.Username, Name: a.Name})
			}
			out.OAuthApps = cfg.OAuthApps
		}
	}
	dirs, err := folders(profile, fs.Args())
	if err != nil && *asJSON && fs.NArg() == 0 {
		dirs = nil // a new profile: no folders yet, which is a state, not an error
	} else if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		out.Repos = append(out.Repos, eng.Status(ctx, abs))
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 1
		}
		return 0
	}
	if !out.Watching {
		fmt.Fprintf(stdout, "synk watch is not running for profile %q\n", profile)
	}
	for _, r := range out.Repos {
		printResult(stdout, r.Repo, r)
		if !r.Time.IsZero() {
			fmt.Fprintf(stdout, "  last pass: %s\n", r.Time.Local().Format("2006-01-02 15:04:05"))
		}
	}
	return 0
}

// statusOutput is the JSON of "synk status --json", read by the GUI.
type statusOutput struct {
	Profile  string        `json:"profile"`
	Watching bool          `json:"watching"` // a "synk watch" process runs for the profile
	Accounts []accountInfo `json:"accounts"` // GitLab logins of the profile
	// OAuthApps are the remembered application IDs per instance (not secret), so the
	// GUI can log in again without asking for them.
	OAuthApps map[string]string `json:"oauth_apps,omitempty"`
	Repos     []state.Result    `json:"repos"`
}

// accountInfo is a login of the profile, without secrets.
type accountInfo struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

// watching reports whether "synk watch" holds the profile's watch lock.
func watching(profile string) bool {
	profDir, err := profileDir(profile)
	if err != nil {
		return false
	}
	return state.Held(filepath.Join(profDir, "watch"))
}

func cmdPause(ctx context.Context, profile string, pause bool, args []string, stdout, stderr io.Writer) int {
	dirs, err := folders(profile, args)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	eng := newEngine()
	code := 0
	for _, d := range dirs {
		abs, err := filepath.Abs(d)
		if err != nil {
			abs = d
		}
		verb := "resumed"
		if pause {
			verb = "paused"
			err = eng.Pause(ctx, abs)
		} else {
			err = eng.Resume(ctx, abs)
		}
		if err != nil {
			fmt.Fprintf(stderr, "synk: %s: %v\n", abs, err)
			code = 1
			continue
		}
		fmt.Fprintf(stdout, "%s: %s\n", abs, verb)
	}
	return code
}

func cmdRemove(profile string, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: synk remove <folder>")
		return 2
	}
	abs, err := filepath.Abs(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	profDir, err := profileDir(profile)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	cfg, err := config.Load(profDir)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	if !cfg.RemoveRepo(abs) {
		fmt.Fprintf(stderr, "synk: %s is not registered in profile %q\n", abs, profile)
		return 1
	}
	if err := config.Save(profDir, cfg); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "%s: removed from profile %q; the folder and its files stay\n", abs, profile)
	return 0
}

func profileDir(profile string) (string, error) {
	base, err := config.BaseDir()
	if err != nil {
		return "", err
	}
	return config.ProfileDir(base, profile)
}

func checkGit(ctx context.Context) error {
	v, err := newGit().Version(ctx)
	if err != nil {
		return fmt.Errorf("git not found or not working: %v", err)
	}
	if !v.AtLeast(git.MinVersion) {
		return fmt.Errorf("git %s is too old, %s or newer required", v, git.MinVersion)
	}
	return nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
