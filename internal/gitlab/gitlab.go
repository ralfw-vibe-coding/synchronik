// Package gitlab talks to the GitLab REST API (architecture 5): who a token belongs to,
// which scopes it has and what access it grants to a project. It uses only net/http.
package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Access levels of GitLab roles.
const (
	Guest      = 10
	Reporter   = 20 // may read the repository
	Developer  = 30 // may push (unless the branch is protected against it)
	Maintainer = 40
	Owner      = 50
)

// Client calls the API of one GitLab instance with one token.
type Client struct {
	Base  string // instance URL, e.g. https://gitlab.com
	Token string
	OAuth bool // Token is an OAuth access token (Bearer), not a personal access token
	HTTP  *http.Client
}

func (c Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// User is the owner of a token.
type User struct {
	Username    string `json:"username"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	CommitEmail string `json:"commit_email"`
}

// AuthorEmail is the address for commits: the commit email if set, else the primary one.
func (u User) AuthorEmail() string {
	if u.CommitEmail != "" {
		return u.CommitEmail
	}
	return u.Email
}

// Error is an HTTP error answer of the API.
type Error struct {
	Status int
	Path   string
}

func (e *Error) Error() string { return fmt.Sprintf("GitLab API %s: HTTP %d", e.Path, e.Status) }

func (c Client) get(ctx context.Context, path string, v any) error {
	_, err := c.getPage(ctx, path, v)
	return err
}

// getPage fetches one page and returns the number of the next page ("" if none).
func (c Client) getPage(ctx context.Context, path string, v any) (next string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.Base, "/")+"/api/v4"+path, nil)
	if err != nil {
		return "", err
	}
	if c.OAuth {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	} else {
		req.Header.Set("PRIVATE-TOKEN", c.Token)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", &Error{Status: resp.StatusCode, Path: path}
	}
	return resp.Header.Get("X-Next-Page"), json.NewDecoder(resp.Body).Decode(v)
}

// CurrentUser returns the owner of the token.
func (c Client) CurrentUser(ctx context.Context) (User, error) {
	var u User
	err := c.get(ctx, "/user", &u)
	return u, err
}

// Scopes returns the scopes of a personal, group or project access token.
func (c Client) Scopes(ctx context.Context) ([]string, error) {
	var t struct {
		Scopes []string `json:"scopes"`
	}
	err := c.get(ctx, "/personal_access_tokens/self", &t)
	return t.Scopes, err
}

// permissions is the access part of a project in API answers.
type permissions struct {
	Project *struct {
		AccessLevel int `json:"access_level"`
	} `json:"project_access"`
	Group *struct {
		AccessLevel int `json:"access_level"`
	} `json:"group_access"`
}

// level is the higher of the project and the group role.
func (p permissions) level() int {
	level := 0
	if p.Project != nil {
		level = p.Project.AccessLevel
	}
	if p.Group != nil && p.Group.AccessLevel > level {
		level = p.Group.AccessLevel
	}
	return level
}

// Project is a repository the user is a member of.
type Project struct {
	Path         string    `json:"path"` // "group/project"
	Name         string    `json:"name"`
	URL          string    `json:"url"` // https clone URL
	AccessLevel  int       `json:"access_level"`
	LastActivity time.Time `json:"last_activity_at"`
}

// Projects lists the projects the user may at least read (role Reporter or higher),
// most recently active first. Projects scheduled for deletion are left out.
func (c Client) Projects(ctx context.Context) ([]Project, error) {
	var all []Project
	page := "1"
	for page != "" {
		var batch []struct {
			Path         string      `json:"path_with_namespace"`
			Name         string      `json:"name_with_namespace"`
			URL          string      `json:"http_url_to_repo"`
			LastActivity time.Time   `json:"last_activity_at"`
			Permissions  permissions `json:"permissions"`
			// set when the project is scheduled for deletion (GitLab deletes with a delay)
			MarkedForDeletion string `json:"marked_for_deletion_on"`
		}
		next, err := c.getPage(ctx, "/projects?membership=true&min_access_level=20&archived=false&order_by=last_activity_at&per_page=100&page="+page, &batch)
		if err != nil {
			return nil, err
		}
		for _, p := range batch {
			// GitLab also renames such projects to "<name>-deletion_scheduled-<id>".
			if p.MarkedForDeletion != "" || strings.Contains(p.Path, "-deletion_scheduled-") {
				continue
			}
			all = append(all, Project{Path: p.Path, Name: p.Name, URL: p.URL, AccessLevel: p.Permissions.level(), LastActivity: p.LastActivity})
		}
		page = next
	}
	return all, nil
}

// RoleName names an access level as GitLab does.
func RoleName(level int) string {
	switch {
	case level >= Owner:
		return "Owner"
	case level >= Maintainer:
		return "Maintainer"
	case level >= Developer:
		return "Developer"
	case level >= Reporter:
		return "Reporter"
	case level >= Guest:
		return "Guest"
	}
	return "none"
}

// ProjectAccess returns the access level the token's user has to a project
// ("group/project"), directly or through a group.
func (c Client) ProjectAccess(ctx context.Context, project string) (int, error) {
	var p struct {
		Permissions permissions `json:"permissions"`
	}
	if err := c.get(ctx, "/projects/"+url.PathEscape(project), &p); err != nil {
		return 0, err
	}
	return p.Permissions.level(), nil
}

// MissingScopes lists the scopes synk needs that a token lacks.
func MissingScopes(have []string) []string {
	got := map[string]bool{}
	for _, s := range have {
		got[s] = true
	}
	if got["api"] { // includes everything
		return nil
	}
	var missing []string
	for _, s := range []string{"read_api", "read_repository", "write_repository"} {
		if !got[s] {
			missing = append(missing, s)
		}
	}
	return missing
}

// Repo is a repository URL taken apart.
type Repo struct {
	Base     string // scheme and host, e.g. https://gitlab.com
	Host     string // host (and port)
	Username string // user in the URL, if any
	Project  string // "group/project" without ".git"
}

// ParseRepoURL splits an http(s) repository URL. ok is false for other remotes
// (local paths, ssh), which synk does not authenticate.
func ParseRepoURL(raw string) (r Repo, ok bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return Repo{}, false
	}
	r.Base = u.Scheme + "://" + u.Host
	r.Host = u.Host
	r.Username = u.User.Username()
	r.Project = strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	return r, r.Project != ""
}

// WithUsername returns the URL with the user name set, so git asks for that user's
// credentials (architecture 7: the user name in the URL selects the account).
func WithUsername(raw, username string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.User = url.User(username)
	return u.String()
}
