package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"synchronik/internal/auth"
	"synchronik/internal/config"
	"synchronik/internal/keychain"
)

// fakeOAuthGitLab implements the device flow, token renewal (refresh tokens work once)
// and the API calls of login, repos and add.
type fakeOAuthGitLab struct {
	mu       sync.Mutex
	polls    int
	gen      int             // generation of the current tokens
	valid    map[string]bool // access and refresh tokens that work
	revoked  []string
	declined bool
}

func (f *fakeOAuthGitLab) issue(w http.ResponseWriter) {
	f.gen++
	a, r := "access"+itoa(f.gen), "refresh"+itoa(f.gen)
	f.valid[a], f.valid[r] = true, true
	json.NewEncoder(w).Encode(map[string]any{"access_token": a, "refresh_token": r, "expires_in": 7200,
		"scope": "read_api read_repository write_repository", "token_type": "Bearer"})
}

func itoa(i int) string { return strconv.Itoa(i) }

func oauthErr(w http.ResponseWriter, code string) {
	w.WriteHeader(http.StatusBadRequest)
	json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func (f *fakeOAuthGitLab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.ParseForm()
	switch r.URL.Path {
	case "/oauth/authorize_device":
		if r.Form.Get("client_id") != "cid" {
			oauthErr(w, "invalid_client")
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"device_code": "dev", "user_code": "ABCD1234",
			"verification_uri": "https://example.test/oauth/device", "verification_uri_complete": "https://example.test/oauth/device?user_code=ABCD1234",
			"expires_in": 300, "interval": 1})
	case "/oauth/token":
		switch r.Form.Get("grant_type") {
		case "urn:ietf:params:oauth:grant-type:device_code":
			f.polls++
			switch {
			case f.declined:
				oauthErr(w, "access_denied")
			case f.polls < 2:
				oauthErr(w, "authorization_pending")
			default:
				f.issue(w)
			}
		case "refresh_token":
			rt := r.Form.Get("refresh_token")
			if !f.valid[rt] || r.Form.Get("client_id") != "cid" {
				oauthErr(w, "invalid_grant")
				return
			}
			delete(f.valid, rt)
			f.issue(w)
		}
	case "/oauth/revoke":
		f.revoked = append(f.revoked, r.Form.Get("token"))
	default:
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !f.valid[tok] {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.EscapedPath() {
		case "/api/v4/user":
			w.Write([]byte(`{"username":"balin.fundin","name":"Balin Fundin","email":"balin@example.test"}`))
		case "/api/v4/projects":
			w.Write([]byte(`[{"path_with_namespace":"team/synk-test","name_with_namespace":"Team / synk-test","http_url_to_repo":"` +
				"http://" + r.Host + `/team/synk-test.git","permissions":{"project_access":null,"group_access":{"access_level":50}}},` +
				`{"path_with_namespace":"team/archiv","name_with_namespace":"Team / archiv","http_url_to_repo":"http://` + r.Host +
				`/team/archiv.git","permissions":{"project_access":{"access_level":20},"group_access":null}}]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

func setupOAuth(t *testing.T) (*fakeOAuthGitLab, *httptest.Server) {
	keychain.UseMemory()
	f := &fakeOAuthGitLab{valid: map[string]bool{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	t.Setenv("SYNK_HOME", t.TempDir())
	old := pollUnit
	pollUnit = time.Millisecond
	t.Cleanup(func() { pollUnit = old })
	oldOpen := openBrowser
	openBrowser = func(string) error { return nil }
	t.Cleanup(func() { openBrowser = oldOpen })
	return f, srv
}

// Login in the browser (device flow): no access token is created by the user; the GUI
// follows the JSON events; git gets the token with the user name "oauth2".
func TestLoginInBrowser(t *testing.T) {
	f, srv := setupOAuth(t)
	var opened string
	openBrowser = func(u string) error { opened = u; return nil }

	code, out, errOut := runIn(t, "", "--profile", "balin", "login", "--json", "--client-id", "cid", srv.URL)
	if code != 0 {
		t.Fatalf("login: exit %d: %s%s", code, out, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var first, last loginEvent
	json.Unmarshal([]byte(lines[0]), &first)
	json.Unmarshal([]byte(lines[len(lines)-1]), &last)
	if first.Event != "code" || first.UserCode != "ABCD1234" || opened != first.VerificationURIComplete {
		t.Errorf("first event %+v, browser opened %q", first, opened)
	}
	if last.Event != "logged_in" || last.Username != "balin.fundin" {
		t.Errorf("last event %+v", last)
	}

	host := strings.TrimPrefix(srv.URL, "http://")
	req := "protocol=http\nhost=" + host + "\nusername=balin.fundin\n"
	if _, out, _ := runIn(t, req, "--profile", "balin", "credential", "get"); out != "username=oauth2\npassword=access1\n" {
		t.Fatalf("credential get: %q", out)
	}

	// Shortly before expiry, the token renews itself, once, even with parallel requests.
	profDir, _ := profileDir("balin")
	account := keychain.Account("balin.fundin", host)
	s, _ := auth.Load("balin", account)
	s.Expires = time.Now().Add(time.Minute)
	auth.Save("balin", account, s)
	var wg sync.WaitGroup
	results := make([]string, 5)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := auth.Valid(context.Background(), "balin", profDir, account, srv.URL)
			if err == nil {
				results[i] = got.Access
			}
		}()
	}
	wg.Wait()
	for _, r := range results {
		if r != "access2" {
			t.Fatalf("parallel renewal: %v", results)
		}
	}
	if _, out, _ := runIn(t, req, "--profile", "balin", "credential", "get"); out != "username=oauth2\npassword=access2\n" {
		t.Fatalf("after renewal: %q", out)
	}

	if code, _, errOut := runIn(t, "", "--profile", "balin", "logout", srv.URL); code != 0 || len(f.revoked) != 1 {
		t.Errorf("logout: %s, revoked %v", errOut, f.revoked)
	}
	// The application ID is remembered beyond logout: logging in again needs no ID.
	f.polls = 0
	if code, _, errOut := runIn(t, "", "--profile", "balin", "login", "--no-browser", srv.URL); code != 0 {
		t.Errorf("login again without --client-id: %s", errOut)
	}
	if cfg, _ := config.Load(profDir); cfg.OAuthApps[srv.URL] != "cid" {
		t.Errorf("oauth apps: %v", cfg.OAuthApps)
	}
}

// A browser still signed in as someone else must not log in a profile whose folders
// belong to another GitLab user.
func TestLoginAsWrongUserIsRefused(t *testing.T) {
	f, srv := setupOAuth(t)
	profDir, _ := profileDir("dwalin")
	cfg := config.Config{}
	cfg.AddRepo(config.Repo{Path: "/tmp/synk-test-dwalin", Remote: strings.Replace(srv.URL, "http://", "http://dwalin.fundin@", 1) + "/team/synk-test.git"})
	config.Save(profDir, cfg)
	code, _, errOut := runIn(t, "", "--profile", "dwalin", "login", "--no-browser", "--client-id", "cid", srv.URL)
	if code == 0 || !strings.Contains(errOut, "belong to dwalin.fundin") || len(f.revoked) != 1 {
		t.Fatalf("exit %d: %s (revoked %v)", code, errOut, f.revoked)
	}
	if cfg, _ := config.Load(profDir); len(cfg.Accounts) != 0 {
		t.Errorf("account saved: %+v", cfg.Accounts)
	}
}

func TestLoginDeclined(t *testing.T) {
	f, srv := setupOAuth(t)
	f.declined = true
	code, _, errOut := runIn(t, "", "--profile", "x", "login", "--no-browser", "--client-id", "cid", srv.URL)
	if code == 0 || !strings.Contains(errOut, "declined") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	// Other instances than gitlab.com need the ID of their OAuth application.
	code, _, errOut = runIn(t, "", "--profile", "x", "login", "--no-browser", srv.URL)
	if code == 0 || !strings.Contains(errOut, "--client-id") {
		t.Errorf("exit %d: %s", code, errOut)
	}
}

// The GUI offers the repositories of the account; "group/project" is enough for add.
func TestReposAndProjectNames(t *testing.T) {
	_, srv := setupOAuth(t)
	runIn(t, "", "--profile", "ralf", "login", "--no-browser", "--client-id", "cid", srv.URL)
	profDir, _ := profileDir("ralf")
	cfg, _ := config.Load(profDir)
	cfg.AddRepo(config.Repo{Path: "/tmp/synk-test", Remote: "http://balin.fundin@" + strings.TrimPrefix(srv.URL, "http://") + "/team/synk-test.git"})
	config.Save(profDir, cfg)

	code, out, errOut := runIn(t, "", "--profile", "ralf", "repos", "--json")
	if code != 0 {
		t.Fatalf("repos: %s", errOut)
	}
	var got reposOutput
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Accounts) != 1 || len(got.Accounts[0].Repos) != 2 {
		t.Fatalf("repos: %v %s", err, out)
	}
	r0, r1 := got.Accounts[0].Repos[0], got.Accounts[0].Repos[1]
	if r0.Role != "Owner" || r0.ReadOnly || len(r0.Folders) != 1 || r1.Role != "Reporter" || !r1.ReadOnly {
		t.Errorf("repos: %+v %+v", r0, r1)
	}
	if _, out, _ := runIn(t, "", "--profile", "ralf", "repos"); !strings.Contains(out, "team/archiv") || !strings.Contains(out, "read-only") {
		t.Errorf("text output: %s", out)
	}
	if u, err := projectURL(profDir, "team/synk-test"); err != nil || u != srv.URL+"/team/synk-test.git" {
		t.Errorf("projectURL: %q %v", u, err)
	}
}
