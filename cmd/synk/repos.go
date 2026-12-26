package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"synchronik/internal/config"
	"synchronik/internal/gitlab"
)

// reposOutput is the JSON of "synk repos --json", read by the GUI to offer repositories.
type reposOutput struct {
	Profile  string         `json:"profile"`
	Accounts []accountRepos `json:"accounts"`
}

type accountRepos struct {
	URL      string     `json:"url"`
	Username string     `json:"username"`
	Error    string     `json:"error,omitempty"`
	Repos    []repoInfo `json:"repos"`
}

type repoInfo struct {
	gitlab.Project
	Role     string   `json:"role"`
	ReadOnly bool     `json:"read_only"`
	Folders  []string `json:"folders,omitempty"` // folders of this profile synchronized with it
}

func cmdRepos(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk repos", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print the list as JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	only := ""
	if fs.NArg() == 1 {
		var err error
		if only, err = instanceURL(fs.Arg(0)); err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 2
		}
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
	out := reposOutput{Profile: profile, Accounts: []accountRepos{}}
	code := 0
	for _, a := range cfg.Accounts {
		if only != "" && a.URL != only {
			continue
		}
		ar := accountRepos{URL: a.URL, Username: a.Username, Repos: []repoInfo{}}
		projects, err := func() ([]gitlab.Project, error) {
			s, err := accountSecret(ctx, profile, profDir, a)
			if err != nil {
				return nil, err
			}
			return s.Client(a.URL).Projects(ctx)
		}()
		if err != nil {
			ar.Error = err.Error()
			code = 1
		}
		for _, p := range projects {
			ar.Repos = append(ar.Repos, repoInfo{Project: p, Role: gitlab.RoleName(p.AccessLevel),
				ReadOnly: p.AccessLevel < gitlab.Developer, Folders: foldersFor(cfg, p.URL)})
		}
		out.Accounts = append(out.Accounts, ar)
	}
	if len(out.Accounts) == 0 {
		fmt.Fprintf(stderr, "synk: profile %q is not logged in to GitLab; run \"synk --profile %s login\"\n", profile, profile)
		return 1
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.Encode(out)
		return code
	}
	for _, a := range out.Accounts {
		fmt.Fprintf(stdout, "%s (%s)\n", a.URL, a.Username)
		if a.Error != "" {
			fmt.Fprintf(stdout, "  error: %s\n", a.Error)
			continue
		}
		if len(a.Repos) == 0 {
			fmt.Fprintln(stdout, "  no repositories; ask to be invited, or create one in GitLab")
		}
		width := 0
		for _, r := range a.Repos {
			width = max(width, len(r.Path))
		}
		for _, r := range a.Repos {
			access := "read-write"
			if r.ReadOnly {
				access = "read-only"
			}
			line := fmt.Sprintf("  %-*s  %-10s  %s", width, r.Path, r.Role, access)
			if len(r.Folders) > 0 {
				line += "  → " + strings.Join(r.Folders, ", ")
			}
			fmt.Fprintln(stdout, line)
		}
	}
	return code
}

// foldersFor lists the profile's folders that synchronize with a repository URL
// (compared without user name and ".git").
func foldersFor(cfg config.Config, repoURL string) []string {
	key := func(u string) string {
		r, ok := gitlab.ParseRepoURL(u)
		if !ok {
			return u
		}
		return strings.ToLower(r.Host + "/" + r.Project)
	}
	want := key(repoURL)
	var dirs []string
	for _, r := range cfg.Repos {
		if key(r.Remote) == want {
			dirs = append(dirs, r.Path)
		}
	}
	return dirs
}
