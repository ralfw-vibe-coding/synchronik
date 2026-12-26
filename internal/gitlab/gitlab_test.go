package gitlab

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.EscapedPath() {
		case "/api/v4/user":
			w.Write([]byte(`{"username":"balin","name":"Balin Fundin","email":"b@x","commit_email":"balin@x"}`))
		case "/api/v4/personal_access_tokens/self":
			w.Write([]byte(`{"scopes":["read_api","read_repository"]}`))
		case "/api/v4/projects/team%2Fsynk-test":
			w.Write([]byte(`{"permissions":{"project_access":{"access_level":20},"group_access":{"access_level":30}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	c := Client{Base: srv.URL, Token: "good"}
	u, err := c.CurrentUser(ctx)
	if err != nil || u.Username != "balin" || u.AuthorEmail() != "balin@x" {
		t.Errorf("user %+v %v", u, err)
	}
	s, err := c.Scopes(ctx)
	if err != nil || !reflect.DeepEqual(MissingScopes(s), []string{"write_repository"}) {
		t.Errorf("scopes %v %v", s, err)
	}
	if lvl, err := c.ProjectAccess(ctx, "team/synk-test"); err != nil || lvl != Developer {
		t.Errorf("access %d %v", lvl, err)
	}
	if _, err := (Client{Base: srv.URL, Token: "bad"}).CurrentUser(ctx); err == nil {
		t.Error("bad token accepted")
	}
}

func TestParseRepoURL(t *testing.T) {
	r, ok := ParseRepoURL("https://balin@gitlab.com/work-with-ease/synk-test.git")
	if !ok || r.Base != "https://gitlab.com" || r.Host != "gitlab.com" || r.Username != "balin" || r.Project != "work-with-ease/synk-test" {
		t.Errorf("%+v %v", r, ok)
	}
	if _, ok := ParseRepoURL("/local/path/server.git"); ok {
		t.Error("local path parsed as URL")
	}
	if got := WithUsername("https://gitlab.com/a/b.git", "dwalin"); got != "https://dwalin@gitlab.com/a/b.git" {
		t.Error(got)
	}
}
