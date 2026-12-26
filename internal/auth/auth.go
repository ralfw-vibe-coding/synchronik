// Package auth keeps the login of a profile's GitLab account in the keychain and renews
// OAuth access tokens before they expire (architecture 7). Callers get a token that
// works now; the user never logs in again as long as the refresh token is valid.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"synchronik/internal/gitlab"
	"synchronik/internal/keychain"
	"synchronik/internal/state"
)

// Kinds of stored logins.
const (
	KindOAuth = "oauth" // from "synk login" in the browser; expires, renewed automatically
	KindToken = "token" // personal access token ("synk login --token")
)

// Secret is what the keychain holds for an account.
type Secret struct {
	Kind     string    `json:"kind"`
	Access   string    `json:"access"`
	Refresh  string    `json:"refresh,omitempty"`
	Expires  time.Time `json:"expires,omitzero"`
	ClientID string    `json:"client_id,omitempty"`
}

// renewBefore is how long before expiry an access token is renewed, so a long git
// operation does not run into the expiry.
const renewBefore = 10 * time.Minute

// Encode turns the secret into the keychain value.
func (s Secret) Encode() string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Decode reads a keychain value. A plain value is a personal access token (step 9).
func Decode(v string) Secret {
	var s Secret
	if strings.HasPrefix(v, "{") && json.Unmarshal([]byte(v), &s) == nil && s.Access != "" {
		return s
	}
	return Secret{Kind: KindToken, Access: v}
}

// FromOAuth builds the secret of a new or renewed OAuth token.
func FromOAuth(t gitlab.OAuthToken, clientID string, now time.Time) Secret {
	s := Secret{Kind: KindOAuth, Access: t.AccessToken, Refresh: t.RefreshToken, ClientID: clientID}
	if t.ExpiresIn > 0 {
		s.Expires = now.Add(time.Duration(t.ExpiresIn) * time.Second)
	}
	return s
}

// NeedsRefresh reports whether the access token should be renewed now.
func (s Secret) NeedsRefresh(now time.Time) bool {
	return s.Kind == KindOAuth && s.Refresh != "" && !s.Expires.IsZero() && now.After(s.Expires.Add(-renewBefore))
}

// GitUsername is the user name git sends with the token. GitLab accepts OAuth tokens
// for git only with the user name "oauth2".
func (s Secret) GitUsername(account string) string {
	if s.Kind == KindOAuth {
		return "oauth2"
	}
	return account
}

// Client returns an API client using the secret.
func (s Secret) Client(base string) gitlab.Client {
	return gitlab.Client{Base: base, Token: s.Access, OAuth: s.Kind == KindOAuth}
}

// Save stores the secret of an account (username@host) of a profile.
func Save(profile, account string, s Secret) error {
	return keychain.Set(profile, account, s.Encode())
}

// Load reads the secret without renewing it.
func Load(profile, account string) (Secret, error) {
	v, err := keychain.Get(profile, account)
	if err != nil {
		return Secret{}, err
	}
	return Decode(v), nil
}

// ErrLoginExpired means the login cannot be renewed; the user logs in again.
var ErrLoginExpired = errors.New("the login has expired or was revoked")

// Valid returns a secret whose access token works now, renewing it if needed.
// Several git processes may ask at the same moment, and a refresh token works only
// once; a lock in the profile directory makes them renew one after the other.
func Valid(ctx context.Context, profile, profDir, account, base string) (Secret, error) {
	s, err := Load(profile, account)
	if err != nil || !s.NeedsRefresh(time.Now()) {
		return s, err
	}
	lock, err := acquire(ctx, filepath.Join(profDir, "auth"))
	if err != nil {
		return s, err
	}
	defer lock.Release()
	if s, err = Load(profile, account); err != nil || !s.NeedsRefresh(time.Now()) {
		return s, err // renewed by another process meanwhile
	}
	t, err := (gitlab.Client{Base: base}).Refresh(ctx, s.ClientID, s.Refresh)
	var oe *gitlab.OAuthError
	if errors.As(err, &oe) && (oe.Code == "invalid_grant" || oe.Status == 401) {
		return s, ErrLoginExpired
	}
	if err != nil {
		return s, err
	}
	s = FromOAuth(t, s.ClientID, time.Now())
	return s, Save(profile, account, s)
}

func acquire(ctx context.Context, dir string) (*state.Lock, error) {
	for {
		l, err := state.Acquire(dir)
		if !errors.Is(err, state.ErrLocked) {
			return l, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
