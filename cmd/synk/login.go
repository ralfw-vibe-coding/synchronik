package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"golang.org/x/term"

	"synchronik/internal/config"
	"synchronik/internal/gitlab"
	"synchronik/internal/keychain"
)

const defaultInstance = "https://gitlab.com"

// newGitLab creates the API client; tests point it to a local server.
var newGitLab = func(base, token string) gitlab.Client { return gitlab.Client{Base: base, Token: token} }

// instanceURL normalizes "gitlab.example.org" or "https://gitlab.example.org/" to scheme://host.
func instanceURL(s string) (string, error) {
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("not a GitLab address: %q", s)
	}
	return u.Scheme + "://" + u.Host, nil
}

func hostOf(instance string) string {
	u, _ := url.Parse(instance)
	return u.Host
}

func cmdLogin(ctx context.Context, profile string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk login", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fromStdin := fs.Bool("token-stdin", false, "read the access token from standard input")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "usage: synk login [--token-stdin] [<gitlab address>]")
		return 2
	}
	instance := defaultInstance
	if fs.NArg() == 1 {
		var err error
		if instance, err = instanceURL(fs.Arg(0)); err != nil {
			fmt.Fprintf(stderr, "synk: %v\n", err)
			return 2
		}
	}
	profDir, err := profileDir(profile)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}

	token, err := readToken(stdin, stderr, instance, *fromStdin)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	if token == "" {
		fmt.Fprintln(stderr, "synk: no token given")
		return 1
	}
	gl := newGitLab(instance, token)
	user, err := gl.CurrentUser(ctx)
	if err != nil {
		var ae *gitlab.Error
		if errors.As(err, &ae) && ae.Status == 401 {
			fmt.Fprintf(stderr, "synk: %s does not accept this token (wrong, revoked or expired)\n", instance)
		} else {
			fmt.Fprintf(stderr, "synk: could not reach %s: %v\n", instance, err)
		}
		return 1
	}
	if scopes, err := gl.Scopes(ctx); err == nil {
		if missing := gitlab.MissingScopes(scopes); len(missing) > 0 {
			fmt.Fprintf(stderr, "synk: the token lacks the scopes %s; create one with read_api, read_repository and write_repository\n", strings.Join(missing, ", "))
			return 1
		}
	}

	cfg, err := config.Load(profDir)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	if old, ok := cfg.Account(instance); ok && old.Username != user.Username {
		_ = keychain.Delete(profile, keychain.Account(old.Username, hostOf(instance)))
	}
	if err := keychain.Set(profile, keychain.Account(user.Username, hostOf(instance)), token); err != nil {
		fmt.Fprintf(stderr, "synk: could not store the token in the keychain: %v\n", err)
		return 1
	}
	cfg.SetAccount(config.Account{URL: instance, Username: user.Username, Name: user.Name, Email: user.AuthorEmail()})
	if err := config.Save(profDir, cfg); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "logged in to %s as %s (%s), profile %q\n", instance, user.Username, user.Name, profile)
	return 0
}

// readToken reads the token hidden from the terminal, or as the first line of stdin.
func readToken(stdin io.Reader, stderr io.Writer, instance string, fromStdin bool) (string, error) {
	if f, ok := stdin.(*os.File); ok && !fromStdin && term.IsTerminal(int(f.Fd())) {
		fmt.Fprintf(stderr, "Access token for %s (create one under Preferences > Access tokens\nwith the scopes read_api, read_repository, write_repository): ", instance)
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(stderr)
		return strings.TrimSpace(string(b)), err
	}
	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func cmdLogout(profile string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		fmt.Fprintln(stderr, "usage: synk logout [<gitlab address>]")
		return 2
	}
	instance := defaultInstance
	if len(args) == 1 {
		var err error
		if instance, err = instanceURL(args[0]); err != nil {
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
	a, ok := cfg.RemoveAccount(instance)
	if !ok {
		fmt.Fprintf(stderr, "synk: not logged in to %s in profile %q\n", instance, profile)
		return 1
	}
	if err := keychain.Delete(profile, keychain.Account(a.Username, hostOf(instance))); err != nil {
		fmt.Fprintf(stderr, "synk: could not remove the token from the keychain: %v\n", err)
		return 1
	}
	if err := config.Save(profDir, cfg); err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "logged out %s from %s, profile %q\n", a.Username, instance, profile)
	return 0
}

// cmdCredential implements git's credential helper protocol (gitcredentials(7)):
// "get" answers with the profile's token for the host; "store" and "erase" are ignored,
// because synk manages its tokens itself ("synk login"/"synk logout").
func cmdCredential(profile string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: synk credential get|store|erase")
		return 2
	}
	req := map[string]string{}
	sc := bufio.NewScanner(stdin)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			req[k] = v
		}
	}
	if args[0] != "get" {
		return 0
	}
	if req["protocol"] != "https" && req["protocol"] != "http" {
		return 0
	}
	profDir, err := profileDir(profile)
	if err != nil {
		return 0
	}
	cfg, err := config.Load(profDir)
	if err != nil {
		return 0
	}
	a, ok := cfg.Account(req["protocol"] + "://" + req["host"])
	if !ok || (req["username"] != "" && req["username"] != a.Username) {
		return 0 // not ours: git fails without asking (GIT_TERMINAL_PROMPT=0)
	}
	token, err := keychain.Get(profile, keychain.Account(a.Username, req["host"]))
	if err != nil {
		return 0
	}
	fmt.Fprintf(stdout, "username=%s\npassword=%s\n", a.Username, token)
	return 0
}
