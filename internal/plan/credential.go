package plan

import (
	"path/filepath"
	"strings"
)

// CredentialHelper is the value of credential.helper that makes git ask synk for the
// token of a profile (architecture 7). Git runs it through its shell.
func CredentialHelper(exe, profile string) string {
	return "!" + ShellQuote(filepath.ToSlash(exe)) + " --profile " + ShellQuote(profile) + " credential"
}

// ShellQuote quotes s for a POSIX shell.
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// IsHTTPRemote reports whether a remote URL uses http(s); only those get synk's credentials.
func IsHTTPRemote(url string) bool {
	return strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://")
}
