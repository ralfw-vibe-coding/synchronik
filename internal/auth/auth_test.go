package auth

import (
	"testing"
	"time"

	"synchronik/internal/gitlab"
)

func TestSecret(t *testing.T) {
	if s := Decode("glpat-abc"); s.Kind != KindToken || s.Access != "glpat-abc" || s.GitUsername("balin") != "balin" {
		t.Errorf("plain token: %+v", s)
	}
	now := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	s := FromOAuth(gitlab.OAuthToken{AccessToken: "a", RefreshToken: "r", ExpiresIn: 7200}, "cid", now)
	if d := Decode(s.Encode()); d != s {
		t.Errorf("round trip: %+v != %+v", d, s)
	}
	if s.GitUsername("balin") != "oauth2" {
		t.Error("OAuth tokens need the user name oauth2 for git")
	}
	if s.NeedsRefresh(now.Add(time.Hour)) || !s.NeedsRefresh(now.Add(115*time.Minute)) {
		t.Error("renewal should start 10 minutes before expiry")
	}
}
