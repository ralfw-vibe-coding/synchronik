package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"golang.org/x/term"

	"synchronik/internal/auth"
	"synchronik/internal/config"
	"synchronik/internal/gitlab"
	"synchronik/internal/keychain"
)

const defaultInstance = "https://gitlab.com"

// pollUnit is the length of a second while waiting for the browser confirmation (tests shorten it).
var pollUnit = time.Second

// openBrowser opens a URL in the default browser (tests replace it).
var openBrowser = func(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	return cmd.Start()
}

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

// loginEvent is one line of "synk login --json", read by the GUI.
type loginEvent struct {
	Event                   string    `json:"event"` // "code", "logged_in", "error"
	URL                     string    `json:"url,omitempty"`
	UserCode                string    `json:"user_code,omitempty"`
	VerificationURI         string    `json:"verification_uri,omitempty"`
	VerificationURIComplete string    `json:"verification_uri_complete,omitempty"`
	ExpiresAt               time.Time `json:"expires_at,omitzero"`
	Username                string    `json:"username,omitempty"`
	Name                    string    `json:"name,omitempty"`
	Code                    string    `json:"code,omitempty"` // error code
	Message                 string    `json:"message,omitempty"`
}

func cmdLogin(ctx context.Context, profile string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("synk login", flag.ContinueOnError)
	fs.SetOutput(stderr)
	withToken := fs.Bool("token", false, "log in with a personal access token instead of the browser")
	fromStdin := fs.Bool("token-stdin", false, "like --token, reading the token from standard input")
	clientID := fs.String("client-id", "", "Application ID of the OAuth application \"Synchronik\" (from your administrator; remembered per GitLab instance)")
	noBrowser := fs.Bool("no-browser", false, "do not open the browser, only show the address")
	asJSON := fs.Bool("json", false, "report progress as JSON lines (for the GUI)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 1 {
		fmt.Fprintln(stderr, "usage: synk login [--token | --token-stdin] [--client-id <id>] [--no-browser] [--json] [<gitlab address>]")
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
	cfg, err := config.Load(profDir)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %v\n", err)
		return 1
	}

	fail := func(code, msg string) int {
		if *asJSON {
			json.NewEncoder(stdout).Encode(loginEvent{Event: "error", URL: instance, Code: code, Message: msg})
		} else {
			fmt.Fprintf(stderr, "synk: %s\n", msg)
		}
		return 1
	}

	var secret auth.Secret
	if *withToken || *fromStdin {
		token, err := readToken(stdin, stderr, instance, *fromStdin)
		if err != nil {
			return fail("token_unreadable", err.Error())
		}
		if token == "" {
			return fail("no_token", "no token given")
		}
		secret = auth.Secret{Kind: auth.KindToken, Access: token}
	} else {
		id := *clientID
		if id == "" {
			id = cfg.OAuthApps[instance]
		}
		if id == "" {
			return fail("no_client_id", fmt.Sprintf("logging in at %s needs the Application ID of your organization's OAuth application \"Synchronik\" (ask your administrator); pass it with --client-id, or log in with --token", instance))
		}
		secret, err = deviceLogin(ctx, instance, id, *noBrowser, *asJSON, stdout, stderr)
		if err != nil {
			var oe *gitlab.OAuthError
			switch {
			case errors.As(err, &oe) && oe.Code == "access_denied":
				return fail("access_denied", "the login was declined (in the browser, or the OAuth application does not allow \"Device authorization grant\")")
			case errors.As(err, &oe) && oe.Code == "expired_token":
				return fail("expired", "the code expired before it was confirmed; run \"synk login\" again")
			case errors.As(err, &oe) && oe.Code == "invalid_client":
				return fail("invalid_client", fmt.Sprintf("%s does not know the OAuth application %s", instance, id))
			}
			return fail("unreachable", fmt.Sprintf("could not log in at %s: %v", instance, err))
		}
	}

	gl := secret.Client(instance)
	user, err := gl.CurrentUser(ctx)
	if err != nil {
		var ae *gitlab.Error
		if errors.As(err, &ae) && ae.Status == 401 {
			return fail("token_rejected", fmt.Sprintf("%s does not accept this token (wrong, revoked or expired)", instance))
		}
		return fail("unreachable", fmt.Sprintf("could not reach %s: %v", instance, err))
	}
	if secret.Kind == auth.KindToken {
		if scopes, err := gl.Scopes(ctx); err == nil {
			if missing := gitlab.MissingScopes(scopes); len(missing) > 0 {
				return fail("missing_scopes", fmt.Sprintf("the token lacks the scopes %s; create one with read_api, read_repository and write_repository", strings.Join(missing, ", ")))
			}
		}
	}

	// The browser may still be signed in as someone else: never give the folders of one
	// GitLab user the login of another.
	if other := foreignFolderUser(cfg, instance, user.Username); other != "" {
		if secret.Kind == auth.KindOAuth {
			_ = (gitlab.Client{Base: instance}).Revoke(ctx, secret.ClientID, secret.Refresh)
		}
		return fail("wrong_user", fmt.Sprintf("GitLab confirmed the login as %s, but the folders of profile %q belong to %s; sign in to GitLab as %s (e.g. in a private browser window, after signing out of GitLab there) and run \"synk login\" again", user.Username, profile, other, other))
	}

	host := hostOf(instance)
	if old, ok := cfg.Account(instance); ok && old.Username != user.Username {
		_ = keychain.Delete(profile, keychain.Account(old.Username, host))
	}
	if err := auth.Save(profile, keychain.Account(user.Username, host), secret); err != nil {
		return fail("keychain", fmt.Sprintf("could not store the login in the keychain: %v", err))
	}
	cfg.SetAccount(config.Account{URL: instance, Username: user.Username, Name: user.Name, Email: user.AuthorEmail()})
	if secret.ClientID != "" {
		if cfg.OAuthApps == nil {
			cfg.OAuthApps = map[string]string{}
		}
		cfg.OAuthApps[instance] = secret.ClientID
	}
	if err := config.Save(profDir, cfg); err != nil {
		return fail("config", err.Error())
	}
	if *asJSON {
		json.NewEncoder(stdout).Encode(loginEvent{Event: "logged_in", URL: instance, Username: user.Username, Name: user.Name})
	} else {
		fmt.Fprintf(stdout, "logged in to %s as %s (%s), profile %q\n", instance, user.Username, user.Name, profile)
	}
	return 0
}

// deviceLogin lets the user confirm the login in the browser (OAuth device flow, RFC 8628).
func deviceLogin(ctx context.Context, instance, clientID string, noBrowser, asJSON bool, stdout, stderr io.Writer) (auth.Secret, error) {
	gl := gitlab.Client{Base: instance}
	d, err := gl.StartDevice(ctx, clientID)
	if err != nil {
		return auth.Secret{}, err
	}
	link := d.VerificationURIComplete
	if link == "" {
		link = d.VerificationURI
	}
	if asJSON {
		json.NewEncoder(stdout).Encode(loginEvent{Event: "code", URL: instance, UserCode: d.UserCode,
			VerificationURI: d.VerificationURI, VerificationURIComplete: d.VerificationURIComplete,
			ExpiresAt: time.Now().Add(time.Duration(d.ExpiresIn) * time.Second)})
	} else {
		fmt.Fprintf(stderr, "To log in, open\n  %s\nand allow Synchronik access (code %s).\n", link, d.UserCode)
	}
	if !noBrowser {
		if err := openBrowser(link); err == nil && !asJSON {
			fmt.Fprintln(stderr, "The browser has been opened. Waiting for your confirmation …")
		}
	}
	t, err := gl.WaitForDevice(ctx, clientID, d, pollUnit)
	if err != nil {
		return auth.Secret{}, err
	}
	if t.Scope != "" {
		if missing := gitlab.MissingScopes(strings.Fields(t.Scope)); len(missing) > 0 {
			return auth.Secret{}, fmt.Errorf("GitLab granted fewer rights than needed (missing %s)", strings.Join(missing, ", "))
		}
	}
	return auth.FromOAuth(t, clientID, time.Now()), nil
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

func cmdLogout(ctx context.Context, profile string, args []string, stdout, stderr io.Writer) int {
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
		fmt.Fprintf(stderr, "synk: not logged in to %s in profile %q (looked in %s; set SYNK_HOME if the profile lives elsewhere)\n", instance, profile, filepath.Join(profDir, "config.json"))
		return 1
	}
	account := keychain.Account(a.Username, hostOf(instance))
	if s, err := auth.Load(profile, account); err == nil && s.Kind == auth.KindOAuth {
		_ = (gitlab.Client{Base: instance}).Revoke(ctx, s.ClientID, s.Refresh) // best effort
	}
	if err := keychain.Delete(profile, account); err != nil {
		fmt.Fprintf(stderr, "synk: could not remove the login from the keychain: %v\n", err)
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
// "get" answers with the profile's token for the host, renewed if it is about to
// expire; "store" and "erase" are ignored, because synk manages its logins itself.
func cmdCredential(ctx context.Context, profile string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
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
	if args[0] != "get" || (req["protocol"] != "https" && req["protocol"] != "http") {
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
	base := req["protocol"] + "://" + req["host"]
	a, ok := cfg.Account(base)
	// GitLab wants "oauth2" as user name for OAuth tokens; git may ask again with it.
	if !ok || (req["username"] != "" && req["username"] != a.Username && req["username"] != "oauth2") {
		return 0 // not ours: git fails without asking (GIT_TERMINAL_PROMPT=0)
	}
	s, err := auth.Valid(ctx, profile, profDir, keychain.Account(a.Username, req["host"]), base)
	if err != nil {
		fmt.Fprintf(stderr, "synk: %s: %v; run \"synk --profile %s login\"\n", base, err, profile)
		return 0
	}
	fmt.Fprintf(stdout, "username=%s\npassword=%s\n", s.GitUsername(a.Username), s.Access)
	return 0
}

// accountSecret returns a working login for an account of the profile.
func accountSecret(ctx context.Context, profile, profDir string, a config.Account) (auth.Secret, error) {
	s, err := auth.Valid(ctx, profile, profDir, keychain.Account(a.Username, hostOf(a.URL)), a.URL)
	if errors.Is(err, keychain.ErrNotFound) || errors.Is(err, auth.ErrLoginExpired) {
		return s, fmt.Errorf("the login of %s at %s is missing or has expired; run \"synk --profile %s login %s\"", a.Username, a.URL, profile, a.URL)
	}
	return s, err
}

// foreignFolderUser returns the GitLab user of a registered folder at the instance that
// differs from username (the user name is part of the folder's remote URL), or "".
func foreignFolderUser(cfg config.Config, instance, username string) string {
	for _, r := range cfg.Repos {
		if repo, ok := gitlab.ParseRepoURL(r.Remote); ok && repo.Base == instance && repo.Username != "" && repo.Username != username {
			return repo.Username
		}
	}
	return ""
}
