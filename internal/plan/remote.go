package plan

import "strings"

// Codes for failures when talking to the server (architecture 7: errors are classified).
const (
	RemoteUnreachable = "server_unreachable" // network, DNS, timeout: try again later
	RemoteAuthFailed  = "auth_failed"        // token missing, wrong or expired: log in again
	RemotePushDenied  = "push_denied"        // the account may not write here (role, protected branch)
)

// ClassifyRemoteError decides from git's error output why talking to the server failed.
func ClassifyRemoteError(stderr string) string {
	s := strings.ToLower(stderr)
	switch {
	case strings.Contains(s, "not allowed to push"),
		strings.Contains(s, "you are not allowed"),
		strings.Contains(s, "error: 403"),
		strings.Contains(s, "protected branch"):
		return RemotePushDenied
	case strings.Contains(s, "authentication failed"),
		strings.Contains(s, "error: 401"),
		strings.Contains(s, "could not read username"),
		strings.Contains(s, "could not read password"),
		strings.Contains(s, "terminal prompts disabled"),
		strings.Contains(s, "invalid username or password"),
		strings.Contains(s, "http basic: access denied"):
		return RemoteAuthFailed
	}
	return RemoteUnreachable
}
