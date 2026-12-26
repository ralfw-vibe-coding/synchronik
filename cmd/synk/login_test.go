package main

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"synchronik/internal/engine"
	"synchronik/internal/gitlab"
	"synchronik/internal/keychain"
)

// fakeGitLab answers the API calls of login and add for two tokens.
func fakeGitLab(t *testing.T) *httptest.Server {
	users := map[string]string{
		"tok-balin":  `{"username":"balin.fundin","name":"Balin Fundin","email":"balin@example.test"}`,
		"tok-dwalin": `{"username":"dwalin.fundin","name":"Dwalin Fundin","email":"dwalin@example.test"}`,
	}
	levels := map[string]string{"tok-balin": "30", "tok-dwalin": "20"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.Header.Get("PRIVATE-TOKEN")
		if users[tok] == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.EscapedPath() {
		case "/api/v4/user":
			w.Write([]byte(users[tok]))
		case "/api/v4/personal_access_tokens/self":
			w.Write([]byte(`{"scopes":["read_api","read_repository","write_repository"]}`))
		case "/api/v4/projects/team%2Fsynk-test":
			w.Write([]byte(`{"permissions":{"project_access":{"access_level":` + levels[tok] + `}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runIn(t *testing.T, input string, args ...string) (int, string, string) {
	t.Helper()
	old := stdin
	stdin = strings.NewReader(input)
	defer func() { stdin = old }()
	var out, errOut bytes.Buffer
	code := run(context.Background(), args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// A19 and architecture 7: each profile logs in on its own; git gets the token of the
// profile from "synk credential"; nothing secret is written to the config.
func TestA19_LoginCredentialLogoutPerProfile(t *testing.T) {
	keychain.UseMemory()
	srv := fakeGitLab(t)
	home := t.TempDir()
	t.Setenv("SYNK_HOME", home)

	if code, _, errOut := runIn(t, "wrong\n", "--profile", "balin", "login", "--token-stdin", srv.URL); code == 0 || !strings.Contains(errOut, "does not accept") {
		t.Fatalf("wrong token: exit %d, %s", code, errOut)
	}
	for _, p := range []string{"balin", "dwalin"} {
		code, out, errOut := runIn(t, "tok-"+p+"\n", "--profile", p, "login", "--token-stdin", srv.URL)
		if code != 0 || !strings.Contains(out, "as "+p+".fundin") {
			t.Fatalf("login %s: exit %d: %s%s", p, code, out, errOut)
		}
	}
	host := strings.TrimPrefix(srv.URL, "http://")
	req := "protocol=http\nhost=" + host + "\n"
	for _, p := range []string{"balin", "dwalin"} {
		code, out, _ := runIn(t, req, "--profile", p, "credential", "get")
		if code != 0 || out != "username="+p+".fundin\npassword=tok-"+p+"\n" {
			t.Fatalf("credential get %s: %q", p, out)
		}
	}
	// Another user name in the URL, another host: no answer.
	if _, out, _ := runIn(t, req+"username=someone\n", "--profile", "balin", "credential", "get"); out != "" {
		t.Errorf("answered for another user: %q", out)
	}
	if _, out, _ := runIn(t, "protocol=https\nhost=elsewhere.test\n", "--profile", "balin", "credential", "get"); out != "" {
		t.Errorf("answered for another host: %q", out)
	}
	if b, _ := filepathGlobRead(home); strings.Contains(b, "tok-") {
		t.Error("token written to a file")
	}

	if code, _, errOut := runIn(t, "", "--profile", "balin", "logout", srv.URL); code != 0 {
		t.Fatalf("logout: %s", errOut)
	}
	if _, out, _ := runIn(t, req, "--profile", "balin", "credential", "get"); out != "" {
		t.Errorf("token still there after logout: %q", out)
	}
}

// F14: "synk add" asks GitLab for the role; Reporters get a read-only folder.
func TestAddChecksAccessRights(t *testing.T) {
	keychain.UseMemory()
	srv := fakeGitLab(t)
	t.Setenv("SYNK_HOME", t.TempDir())
	repo, _ := gitlab.ParseRepoURL(srv.URL + "/team/synk-test.git")

	for _, c := range []struct {
		profile  string
		readOnly bool
	}{{"balin", false}, {"dwalin", true}} {
		profDir, _ := profileDir(c.profile)
		o := engine.AddOptions{Remote: srv.URL + "/team/synk-test.git"}
		if err := prepareGitLabAdd(context.Background(), profDir, c.profile, repo, &o); err == nil || !strings.Contains(err.Error(), "not logged in") {
			t.Fatalf("%s without login: %v", c.profile, err)
		}
		runIn(t, "tok-"+c.profile+"\n", "--profile", c.profile, "login", "--token-stdin", srv.URL)
		if err := prepareGitLabAdd(context.Background(), profDir, c.profile, repo, &o); err != nil {
			t.Fatal(err)
		}
		want := strings.Replace(srv.URL, "http://", "http://"+c.profile+".fundin@", 1) + "/team/synk-test.git"
		if o.ReadOnly != c.readOnly || o.Remote != want || !strings.HasSuffix(o.UserName, "Fundin") || o.UserEmail != c.profile+"@example.test" {
			t.Errorf("%s: %+v", c.profile, o)
		}
	}
	other, _ := gitlab.ParseRepoURL(srv.URL + "/team/secret.git")
	profDir, _ := profileDir("balin")
	o := engine.AddOptions{Remote: srv.URL + "/team/secret.git"}
	if err := prepareGitLabAdd(context.Background(), profDir, "balin", other, &o); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("unknown project: %v", err)
	}
}

// The GUI asks a new profile for its state: no folders and no login is a state, not an error.
func TestStatusJSONOfNewProfile(t *testing.T) {
	t.Setenv("SYNK_HOME", t.TempDir())
	code, out, errOut := runIn(t, "", "--profile", "neu", "status", "--json")
	if code != 0 || !strings.Contains(out, `"accounts": []`) || !strings.Contains(out, `"repos": []`) {
		t.Errorf("exit %d: %s%s", code, out, errOut)
	}
}

func TestNoFoldersSaysWhereItLooked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SYNK_HOME", home)
	_, _, errOut := runIn(t, "", "--profile", "anna", "status")
	if !strings.Contains(errOut, filepath.Join(home, "profiles", "anna", "config.json")) || !strings.Contains(errOut, "SYNK_HOME") {
		t.Errorf("stderr: %q", errOut)
	}
}

// filepathGlobRead concatenates all files below dir.
func filepathGlobRead(dir string) (string, error) {
	var all strings.Builder
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		all.Write(b)
		return err
	})
	return all.String(), err
}
