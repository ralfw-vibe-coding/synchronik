// Package config stores per-profile settings (architecture section 7).
// Each profile lives in <base>/profiles/<name>/config.json, where <base> is
// $SYNK_HOME or <os.UserConfigDir()>/synchronik.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// Repo is one synchronized folder.
type Repo struct {
	Path   string `json:"path"`   // absolute local folder
	Remote string `json:"remote"` // remote URL
}

// Account is a GitLab login of the profile. The token is in the system keychain, never
// here (architecture 7).
type Account struct {
	URL      string `json:"url"`      // instance, e.g. https://gitlab.com
	Username string `json:"username"` // GitLab user name
	Name     string `json:"name"`     // display name, author of commits
	Email    string `json:"email"`    // commit email
}

// Config is the configuration of one profile.
type Config struct {
	Accounts []Account `json:"accounts,omitempty"`
	// OAuthApps maps a GitLab instance URL to the Application ID of the organization's
	// OAuth application "Synchronik". It is kept across logout, so logging in again
	// needs no ID. synk itself contains none (architecture 7).
	OAuthApps map[string]string `json:"oauth_apps,omitempty"`
	Repos     []Repo            `json:"repos"`
}

// SetAccount adds or replaces the account for an instance (one per instance and profile;
// several people on one computer use several profiles, A19).
func (c *Config) SetAccount(a Account) {
	for i := range c.Accounts {
		if c.Accounts[i].URL == a.URL {
			c.Accounts[i] = a
			return
		}
	}
	c.Accounts = append(c.Accounts, a)
}

// Account returns the account for an instance URL.
func (c *Config) Account(url string) (Account, bool) {
	for _, a := range c.Accounts {
		if a.URL == url {
			return a, true
		}
	}
	return Account{}, false
}

// RemoveAccount removes the account for an instance URL.
func (c *Config) RemoveAccount(url string) (Account, bool) {
	for i, a := range c.Accounts {
		if a.URL == url {
			c.Accounts = append(c.Accounts[:i], c.Accounts[i+1:]...)
			return a, true
		}
	}
	return Account{}, false
}

// BaseDir returns synk's configuration base directory.
func BaseDir() (string, error) {
	if h := os.Getenv("SYNK_HOME"); h != "" {
		return h, nil
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "synchronik"), nil
}

var profileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ProfileDir returns the directory of a profile.
func ProfileDir(base, profile string) (string, error) {
	if !profileRe.MatchString(profile) {
		return "", fmt.Errorf("invalid profile name %q", profile)
	}
	return filepath.Join(base, "profiles", profile), nil
}

// Load reads a profile's config. A missing file yields an empty config.
func Load(profileDir string) (Config, error) {
	var c Config
	b, err := os.ReadFile(filepath.Join(profileDir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(b, &c)
	return c, err
}

// Save writes a profile's config atomically.
func Save(profileDir string, c Config) error {
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(profileDir, "config.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(profileDir, "config.json"))
}

// AddRepo adds or updates a repo entry (identified by its path, L9/architecture 7).
func (c *Config) AddRepo(r Repo) {
	for i := range c.Repos {
		if c.Repos[i].Path == r.Path {
			c.Repos[i] = r
			return
		}
	}
	c.Repos = append(c.Repos, r)
}

// RemoveRepo removes the repo entry of a folder. It reports whether there was one.
func (c *Config) RemoveRepo(path string) bool {
	for i := range c.Repos {
		if c.Repos[i].Path == path {
			c.Repos = append(c.Repos[:i], c.Repos[i+1:]...)
			return true
		}
	}
	return false
}
