// Package keychain stores access tokens in the system's credential store: the macOS
// keychain, the Windows Credential Manager or the Secret Service on Linux (F1,
// architecture 7). Entries are named "synk/<profile>" with one account per GitLab user
// ("<username>@<host>"). Secrets never appear in files, logs or process arguments.
package keychain

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// ErrNotFound means there is no token for the account.
var ErrNotFound = errors.New("no token stored")

// Service is the name of a profile's entries.
func Service(profile string) string { return "synk/" + profile }

// Account names the entry of a GitLab user on a host.
func Account(username, host string) string { return username + "@" + host }

// Set stores a token.
func Set(profile, account, secret string) error {
	return keyring.Set(Service(profile), account, secret)
}

// Get returns a stored token.
func Get(profile, account string) (string, error) {
	s, err := keyring.Get(Service(profile), account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return s, err
}

// Delete removes a stored token; a missing one is no error.
func Delete(profile, account string) error {
	err := keyring.Delete(Service(profile), account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// UseMemory replaces the system store by an in-memory one (tests).
func UseMemory() { keyring.MockInit() }
