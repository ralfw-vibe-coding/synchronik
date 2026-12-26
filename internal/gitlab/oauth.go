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

// synk contains no OAuth application ID: every organization registers its own
// application "Synchronik" and gives its ID to "synk login --client-id" (architecture 7).

// OAuthScopes are the scopes synk asks for.
var OAuthScopes = []string{"read_api", "read_repository", "write_repository"}

// DeviceCode is the answer to the start of a device authorization (RFC 8628).
type DeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"` // seconds
	Interval                int    `json:"interval"`   // seconds between polls
}

// OAuthToken is an access token with the token that renews it.
type OAuthToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"` // seconds
	Scope        string `json:"scope"`
}

// OAuthError is an error answer of the OAuth endpoints ("authorization_pending",
// "slow_down", "expired_token", "access_denied", "invalid_grant", …).
type OAuthError struct {
	Code        string `json:"error"`
	Description string `json:"error_description"`
	Status      int    `json:"-"`
}

func (e *OAuthError) Error() string {
	if e.Description != "" {
		return e.Code + ": " + e.Description
	}
	return e.Code
}

func (c Client) postForm(ctx context.Context, path string, form url.Values, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.Base, "/")+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		oe := &OAuthError{Status: resp.StatusCode}
		if json.NewDecoder(resp.Body).Decode(oe) != nil || oe.Code == "" {
			oe.Code = fmt.Sprintf("http_%d", resp.StatusCode)
		}
		return oe
	}
	if v == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// StartDevice begins a device authorization: the user confirms the returned code in
// the browser. GitLab answers access_denied if the application does not allow the
// device flow (option "Device authorization grant").
func (c Client) StartDevice(ctx context.Context, clientID string) (DeviceCode, error) {
	var d DeviceCode
	err := c.postForm(ctx, "/oauth/authorize_device", url.Values{
		"client_id": {clientID}, "scope": {strings.Join(OAuthScopes, " ")},
	}, &d)
	return d, err
}

// PollDevice asks once whether the user has confirmed. Until then it returns an
// *OAuthError with Code "authorization_pending" (or "slow_down").
func (c Client) PollDevice(ctx context.Context, clientID, deviceCode string) (OAuthToken, error) {
	var t OAuthToken
	err := c.postForm(ctx, "/oauth/token", url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"device_code": {deviceCode},
		"client_id":   {clientID},
	}, &t)
	return t, err
}

// WaitForDevice polls until the user confirmed, declined or the code expired.
// unit is the length of a second (shorter in tests).
func (c Client) WaitForDevice(ctx context.Context, clientID string, d DeviceCode, unit time.Duration) (OAuthToken, error) {
	interval := max(d.Interval, 1)
	deadline := time.Now().Add(time.Duration(max(d.ExpiresIn, 60)) * unit)
	for {
		select {
		case <-ctx.Done():
			return OAuthToken{}, ctx.Err()
		case <-time.After(time.Duration(interval) * unit):
		}
		t, err := c.PollDevice(ctx, clientID, d.DeviceCode)
		var oe *OAuthError
		switch {
		case err == nil:
			return t, nil
		case asOAuth(err, &oe) && oe.Code == "authorization_pending":
		case asOAuth(err, &oe) && oe.Code == "slow_down":
			interval += 5
		default:
			return OAuthToken{}, err
		}
		if time.Now().After(deadline) {
			return OAuthToken{}, &OAuthError{Code: "expired_token"}
		}
	}
}

func asOAuth(err error, target **OAuthError) bool {
	oe, ok := err.(*OAuthError)
	if ok {
		*target = oe
	}
	return ok
}

// Refresh exchanges a refresh token for a new access token. GitLab also returns a new
// refresh token; the old one is no longer valid.
func (c Client) Refresh(ctx context.Context, clientID, refreshToken string) (OAuthToken, error) {
	var t OAuthToken
	err := c.postForm(ctx, "/oauth/token", url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refreshToken},
		"client_id":     {clientID},
	}, &t)
	return t, err
}

// Revoke invalidates a token (logout). Errors are not important: the token is deleted locally anyway.
func (c Client) Revoke(ctx context.Context, clientID, token string) error {
	return c.postForm(ctx, "/oauth/revoke", url.Values{"client_id": {clientID}, "token": {token}}, nil)
}
